package crawler

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

// Request represents a crawl request with metadata.
type Request struct {
	URL     string
	Method  string
	Headers map[string]string
	Cookies []*http.Cookie
	Body    io.Reader
	Meta    map[string]interface{} // caller-defined metadata
}

// Response wraps the HTTP response body and metadata.
type Response struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
	URL        string
	Duration   time.Duration
	ProxyUsed  string
}

// Engine is the core HTTP crawling engine with anti-detection features.
type Engine struct {
	client      *http.Client
	maxRetries  int
	delayMin    time.Duration
	delayMax    time.Duration
	userAgents  []string
	proxy       func(*http.Request) (*url.URL, error)
	lastRequest time.Time
	antiDetect  *AntiDetect // integrated anti-detection system
}

// Option configures the Engine.
type Option func(*Engine)

// WithTimeout sets the HTTP request timeout.
func WithTimeout(d time.Duration) Option {
	return func(e *Engine) {
		e.client.Timeout = d
	}
}

// WithRetries sets max retry count.
func WithRetries(n int) Option {
	return func(e *Engine) { e.maxRetries = n }
}

// WithDelay sets the random delay range between requests.
func WithDelay(min, max time.Duration) Option {
	return func(e *Engine) { e.delayMin = min; e.delayMax = max }
}

// WithProxy sets a proxy function for all requests.
func WithProxy(proxyFn func(*http.Request) (*url.URL, error)) Option {
	return func(e *Engine) { e.proxy = proxyFn }
}

// WithTLSVerify controls TLS certificate verification.
func WithTLSVerify(skip bool) Option {
	return func(e *Engine) {
		if skip {
			e.client.Transport = &http.Transport{
				TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
				Proxy:               e.proxy,
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 20,
				IdleConnTimeout:     90 * time.Second,
			}
		}
	}
}

// WithAntiDetect enables the anti-detection system with the given config.
func WithAntiDetect(cfg AntiDetectConfig) Option {
	return func(e *Engine) {
		ad := NewAntiDetect(cfg)
		e.antiDetect = ad
		// Replace transport with stealth transport
		e.client.Transport = ad.GetTransport()
		// Sync proxy
		if e.proxy != nil {
			ad.transport.proxyFn = e.proxy
		}
	}
}

// WithStealthMode enables maximum anti-detection (convenience shortcut).
func WithStealthMode() Option {
	return WithAntiDetect(StealthAntiDetectConfig())
}

// WithFastMode enables minimal anti-detection for speed-critical tasks.
func WithFastMode() Option {
	return WithAntiDetect(FastAntiDetectConfig())
}

// NewEngine creates a crawling engine with the given options.
func NewEngine(opts ...Option) *Engine {
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
	}
	e := &Engine{
		client: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		maxRetries: 3,
		delayMin:   1 * time.Second,
		delayMax:   5 * time.Second,
		userAgents: defaultUserAgents(),
	}
	for _, opt := range opts {
		opt(e)
	}
	// Apply proxy to transport
	if e.proxy != nil && e.antiDetect == nil {
		transport.Proxy = e.proxy
	}
	return e
}

// Fetch executes a single HTTP request with retry, delay, and anti-detection.
func (e *Engine) Fetch(ctx context.Context, req *Request) (*Response, error) {
	var lastErr error
	for attempt := 0; attempt <= e.maxRetries; attempt++ {
		if attempt > 0 {
			delay := e.backoffDelay(attempt)
			logger.Info("retrying request", "attempt", attempt, "delay", delay, "url", req.URL)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}

		// Anti-detection preparation (behavior delay, session, headers, cookies)
		if e.antiDetect != nil && e.antiDetect.IsEnabled() {
			if err := e.antiDetect.PrepareRequest(ctx, req.URL, req); err != nil {
				if IsAntiBlockError(err) {
					logger.Warn("anti-block detected, will retry with new identity",
						"url", req.URL, "error", err)
					lastErr = err
					// Rotate and retry
					e.antiDetect.RotateAll()
					continue
				}
				return nil, err
			}
		} else {
			// Legacy rate limiting delay
			e.rateLimitDelay()
		}

		resp, err := e.doRequest(ctx, req)
		if err != nil {
			lastErr = err
			logger.Warn("request failed", "attempt", attempt, "url", req.URL, "error", err)
			continue
		}

		// Anti-detection response processing (CAPTCHA detection, session cookies)
		if e.antiDetect != nil && e.antiDetect.IsEnabled() {
			if processErr := e.antiDetect.ProcessResponse(ctx, resp, req.URL); processErr != nil {
				if IsAntiBlockError(processErr) {
					logger.Warn("anti-block in response",
						"url", req.URL, "status", resp.StatusCode, "error", processErr)
					lastErr = processErr
					// Rotate identity and retry
					e.antiDetect.RotateAll()
					continue
				}
				// Non-fatal processing error, return the response anyway
				logger.Warn("anti-detect response processing warning",
					"url", req.URL, "error", processErr)
			}
		}

		// Handle HTTP errors
		if resp.StatusCode >= 500 {
			resp.Body = nil
			lastErr = fmt.Errorf("server error: %d", resp.StatusCode)
			logger.Warn("server error", "status", resp.StatusCode, "url", req.URL)
			continue
		}

		if resp.StatusCode == 429 {
			retryAfter := 30 * time.Second
			logger.Warn("rate limited, backing off", "url", req.URL)
			// Rotate identity on rate limit
			if e.antiDetect != nil {
				e.antiDetect.RotateAll()
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryAfter):
			}
			continue
		}

		// Handle 403 (likely anti-bot)
		if resp.StatusCode == 403 {
			if e.antiDetect != nil {
				parsedURL, _ := url.Parse(req.URL)
				e.antiDetect.Rotate(parsedURL.Host)
				logger.Warn("403 received, rotated identity", "url", req.URL)
			}
			lastErr = fmt.Errorf("forbidden: %d", resp.StatusCode)
			continue
		}

		return resp, nil
	}
	return nil, fmt.Errorf("max retries (%d) exceeded for %s: %w", e.maxRetries, req.URL, lastErr)
}

// doRequest executes one HTTP request.
func (e *Engine) doRequest(ctx context.Context, req *Request) (*Response, error) {
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, req.Body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Apply headers
	if e.antiDetect != nil && e.antiDetect.IsEnabled() {
		// Anti-detect already prepared headers in req.Headers
		e.applyAntiDetectHeaders(httpReq, req)
	} else {
		// Legacy header application
		e.applyHeaders(httpReq, req)
	}

	// Cookies
	for _, c := range req.Cookies {
		httpReq.AddCookie(c)
	}

	start := time.Now()
	httpResp, err := e.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	duration := time.Since(start)
	proxyUsed := ""
	if e.proxy != nil {
		if pu, err := e.proxy(httpReq); err == nil {
			proxyUsed = pu.String()
		}
	}

	return &Response{
		StatusCode: httpResp.StatusCode,
		Body:       body,
		Headers:    httpResp.Header,
		URL:        httpResp.Request.URL.String(),
		Duration:   duration,
		ProxyUsed:  proxyUsed,
	}, nil
}

// applyAntiDetectHeaders applies headers prepared by the anti-detection system.
func (e *Engine) applyAntiDetectHeaders(req *http.Request, crawlReq *Request) {
	// First apply anti-detect prepared headers
	for k, v := range crawlReq.Headers {
		req.Header.Set(k, v)
	}
	// Apply any additional cookies not already in anti-detect session
	for _, c := range crawlReq.Cookies {
		req.AddCookie(c)
	}
}

// applyHeaders sets anti-detection headers (legacy fallback).
func (e *Engine) applyHeaders(req *http.Request, crawlReq *Request) {
	// Random User-Agent
	req.Header.Set("User-Agent", e.randomUserAgent())

	// Standard browser headers
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	req.Header.Set("Connection", "keep-alive")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Cache-Control", "max-age=0")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-User", "?1")
	req.Header.Set("Sec-Ch-Ua", `"Chromium";v="124", "Google Chrome";v="124"`)
	req.Header.Set("Sec-Ch-Ua-Mobile", "?0")
	req.Header.Set("Sec-Ch-Ua-Platform", `"Windows"`)

	// Caller overrides
	for k, v := range crawlReq.Headers {
		req.Header.Set(k, v)
	}

	// Referer: set from meta if available
	if crawlReq.Meta != nil {
		if referer, ok := crawlReq.Meta["referer"].(string); ok {
			req.Header.Set("Referer", referer)
		} else {
			req.Header.Set("Referer", req.URL.Scheme+"://"+req.URL.Host+"/")
		}
	}
}

// rateLimitDelay adds a random delay between requests (legacy).
func (e *Engine) rateLimitDelay() {
	if e.delayMin <= 0 {
		return
	}
	delay := randomDuration(e.delayMin, e.delayMax)
	if elapsed := time.Since(e.lastRequest); elapsed < delay {
		time.Sleep(delay - elapsed)
	}
	e.lastRequest = time.Now()
}

// backoffDelay returns an exponential backoff delay.
func (e *Engine) backoffDelay(attempt int) time.Duration {
	base := e.delayMax
	delay := base * time.Duration(1<<uint(attempt))
	jitter := time.Duration(rand.Int63n(int64(base)))
	return delay + jitter
}

// randomUserAgent returns a random browser User-Agent string.
func (e *Engine) randomUserAgent() string {
	if len(e.userAgents) == 0 {
		return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	}
	return e.userAgents[rand.Intn(len(e.userAgents))]
}

// GetAntiDetect returns the anti-detection system (nil if not enabled).
func (e *Engine) GetAntiDetect() *AntiDetect {
	return e.antiDetect
}

// AntiDetectStats returns anti-detection statistics.
func (e *Engine) AntiDetectStats() map[string]interface{} {
	if e.antiDetect == nil {
		return map[string]interface{}{"enabled": false}
	}
	return e.antiDetect.Stats()
}

func randomDuration(min, max time.Duration) time.Duration {
	if min >= max {
		return min
	}
	return min + time.Duration(rand.Int63n(int64(max-min)))
}

// defaultUserAgents returns a pool of realistic browser User-Agent strings.
func defaultUserAgents() []string {
	return []string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:125.0) Gecko/20100101 Firefox/125.0",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36 Edg/124.0.0.0",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
	}
}

// BuildSearchURL constructs a search URL for the given platform and keyword.
func BuildSearchURL(platform, keyword string, page int) string {
	encoded := url.QueryEscape(keyword)
	switch strings.ToLower(platform) {
	case "jd":
		return fmt.Sprintf("https://search.jd.com/Search?keyword=%s&page=%d", encoded, page)
	case "taobao", "tmall":
		return fmt.Sprintf("https://s.taobao.com/search?q=%s&page=%d", encoded, page)
	case "pdd":
		return fmt.Sprintf("https://mobile.yangkeduo.com/proxy/api/search?q=%s&page=%d", encoded, page)
	case "amazon":
		return fmt.Sprintf("https://www.amazon.com/s?k=%s&page=%d", encoded, page)
	case "shopee":
		return fmt.Sprintf("https://shopee.com/api/v4/search/search_items?keyword=%s&page=%d", encoded, page)
	case "lazada":
		return fmt.Sprintf("https://www.lazada.com/catalog/?q=%s&page=%d", encoded, page)
	case "1688":
		return fmt.Sprintf("https://s.1688.com/selloffer/offer_search.htm?keywords=%s&page=%d", encoded, page)
	default:
		return fmt.Sprintf("%s&keyword=%s&page=%d", platform, encoded, page)
	}
}

// IsProductURL checks if a URL looks like a product detail page.
func IsProductURL(platform, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	path := strings.ToLower(u.Path)
	switch strings.ToLower(platform) {
	case "jd":
		return strings.Contains(path, "/item") || strings.Contains(path, "item.jd.com")
	case "taobao":
		return strings.Contains(path, "/item.htm") || strings.Contains(path, "detail.tmall.com")
	case "tmall":
		return strings.Contains(path, "/item.htm") || strings.Contains(path, "detail.tmall.com")
	case "pdd":
		return strings.Contains(path, "/goods") || strings.Contains(path, "yangkeduo.com")
	case "amazon":
		return strings.Contains(path, "/dp/") || strings.Contains(path, "/product/")
	case "shopee":
		return strings.Contains(path, "/product/")
	case "lazada":
		return strings.Contains(path, "/products/")
	default:
		return strings.Contains(path, "item") || strings.Contains(path, "product") || strings.Contains(path, "detail")
	}
}
