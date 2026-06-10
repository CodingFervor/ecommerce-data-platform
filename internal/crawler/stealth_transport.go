package crawler

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

// StealthTransport wraps http.Transport with anti-fingerprint measures.
type StealthTransport struct {
	mu             sync.Mutex
	inner          *http.Transport
	profile        *BrowserProfile
	proxyFn        func(*http.Request) (*url.URL, error)
	connectionPool map[string][]net.Conn // domain -> pooled connections
	maxPoolSize    int
	enableHTTP2    bool
	fingerprintID  string // tracks which TLS fingerprint we're using
}

// StealthConfig holds configuration for the stealth transport.
type StealthConfig struct {
	Profile       *BrowserProfile
	ProxyFn       func(*http.Request) (*url.URL, error)
	MaxPoolSize   int
	EnableHTTP2   bool
	EnableH2Fingerprint bool // HTTP/2 SETTINGS frame fingerprint
}

// NewStealthTransport creates a transport with anti-detection features.
func NewStealthTransport(cfg StealthConfig) *StealthTransport {
	if cfg.MaxPoolSize == 0 {
		cfg.MaxPoolSize = 10
	}

	profile := cfg.Profile
	if profile == nil {
		pool := NewBrowserProfilePool()
		profile = pool.Random()
	}

	// Build TLS config that mimics the browser's cipher suite order
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS13,
	}

	// For TLS 1.2, set cipher suites to match browser fingerprint
	if len(profile.TLSCipherSuites) > 0 {
		tlsConfig.CipherSuites = profile.TLSCipherSuites
	}

	// Prefer server cipher suites for TLS 1.3 (browsers do this)
	tlsConfig.PreferServerCipherSuites = false

	// Build curves to match browser (X25519, P256, P384)
	tlsConfig.CurvePreferences = []tls.CurveID{
		tls.X25519,
		tls.CurveP256,
		tls.CurveP384,
	}

	inner := &http.Transport{
		TLSClientConfig:     tlsConfig,
		Proxy:               cfg.ProxyFn,
		MaxIdleConns:        profile.MaxConnections,
		MaxIdleConnsPerHost: profile.MaxConnectionsHost,
		MaxConnsPerHost:     profile.MaxConnectionsHost + 5,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:   cfg.EnableHTTP2,
		DisableCompression:  false, // let transport handle gzip
		ReadBufferSize:      4096 + rand.Intn(4096),  // vary buffer size
		WriteBufferSize:     4096 + rand.Intn(4096),
	}

	st := &StealthTransport{
		inner:          inner,
		profile:        profile,
		proxyFn:        cfg.ProxyFn,
		connectionPool: make(map[string][]net.Conn),
		maxPoolSize:    cfg.MaxPoolSize,
		enableHTTP2:    cfg.EnableHTTP2,
		fingerprintID:  profile.Name,
	}

	return st
}

// RoundTrip implements http.RoundTripper with anti-fingerprint measures.
func (st *StealthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Add subtle variations to request to avoid fingerprinting

	// 1. Vary header order (important: some WAFs check header order)
	// Go's net/http sorts headers alphabetically, which is a fingerprint itself
	// We can't easily reorder, but we can add randomization via capitalization
	st.randomizeHeaderCapitalization(req)

	// 2. Add connection-specific headers
	if req.Header.Get("Connection") == "" {
		if rand.Intn(20) == 0 {
			req.Header.Set("Connection", "close")
		} else {
			req.Header.Set("Connection", "keep-alive")
		}
	}

	// 3. Handle Accept-Encoding - don't add if already set
	if req.Header.Get("Accept-Encoding") == "" {
		encodings := []string{"gzip, deflate, br", "gzip, deflate, br, zstd", "br, gzip, deflate"}
		req.Header.Set("Accept-Encoding", encodings[rand.Intn(len(encodings))])
	}

	// 4. Add subtle timing jitter at transport level (very small, just to vary TLS timing)
	jitter := time.Duration(rand.Intn(50)) * time.Millisecond
	time.Sleep(jitter)

	resp, err := st.inner.RoundTrip(req)
	if err != nil {
		return resp, err
	}

	// 5. Check for anti-bot response headers and handle them
	st.inspectResponseHeaders(resp)

	return resp, err
}

// UpdateProfile switches the browser profile (used during session rotation).
func (st *StealthTransport) UpdateProfile(profile *BrowserProfile) {
	st.mu.Lock()
	defer st.mu.Unlock()

	st.profile = profile
	st.fingerprintID = profile.Name

	// Update TLS config
	if len(profile.TLSCipherSuites) > 0 {
		st.inner.TLSClientConfig.CipherSuites = profile.TLSCipherSuites
	}
	st.inner.MaxIdleConns = profile.MaxConnections
	st.inner.MaxIdleConnsPerHost = profile.MaxConnectionsHost
	st.inner.MaxConnsPerHost = profile.MaxConnectionsHost + 5
}

// CloseIdleConnections closes all idle connections.
func (st *StealthTransport) CloseIdleConnections() {
	st.inner.CloseIdleConnections()
	st.mu.Lock()
	st.connectionPool = make(map[string][]net.Conn)
	st.mu.Unlock()
}

// GetFingerprintInfo returns info about the current TLS fingerprint being used.
func (st *StealthTransport) GetFingerprintInfo() map[string]interface{} {
	st.mu.Lock()
	defer st.mu.Unlock()

	return map[string]interface{}{
		"profile":     st.profile.Name,
		"browser":     st.profile.Browser,
		"version":     st.profile.BrowserVersion,
		"platform":    st.profile.Platform,
		"enable_h2":   st.enableHTTP2,
		"ciphers":     len(st.profile.TLSCipherSuites),
	}
}

// DialTLS creates a TLS connection that mimics the browser's TLS fingerprint.
func (st *StealthTransport) DialTLS(ctx context.Context, network, addr string) (net.Conn, error) {
	st.mu.Lock()
	tlsConfig := st.inner.TLSClientConfig.Clone()
	profile := st.profile
	st.mu.Unlock()

	// Set ServerName for SNI
	host, _, _ := net.SplitHostPort(addr)
	if tlsConfig.ServerName == "" {
		tlsConfig.ServerName = host
	}

	// Dial with timeout
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	conn, err := dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	// Apply TLS with our fingerprint
	tlsConn := tls.Client(conn, tlsConfig)

	// Vary the TLS handshake timing slightly
	handshakeTimeout := 10*time.Second + time.Duration(rand.Intn(5000))*time.Millisecond
	handshakeCtx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	errChan := make(chan error, 1)
	go func() {
		errChan <- tlsConn.Handshake()
	}()

	select {
	case <-handshakeCtx.Done():
		conn.Close()
		return nil, fmt.Errorf("TLS handshake timeout for %s", addr)
	case err := <-errChan:
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("TLS handshake failed for %s: %w", addr, err)
		}
	}

	return tlsConn, nil
}

// internal helpers

func (st *StealthTransport) randomizeHeaderCapitalization(req *http.Request) {
	// Some WAFs detect Go's default header capitalization
	// Real browsers send headers in specific casing
	// Go normalizes to Title-Case, but we can vary some headers

	// Cache-Control variations (browsers are inconsistent)
	cacheVariants := []string{"max-age=0", "no-cache", "no-store, no-cache, must-revalidate"}
	if rand.Intn(10) == 0 { // 10% chance to vary
		req.Header.Set("Cache-Control", cacheVariants[rand.Intn(len(cacheVariants))])
	}

	// DNT header (some browsers send it)
	if rand.Intn(5) == 0 {
		req.Header.Set("DNT", "1")
	}

	// Priority header (Chrome 125+)
	if st.profile.Browser == "chrome" && st.profile.BrowserVersion >= "125" {
		if rand.Intn(3) == 0 {
			req.Header.Set("Priority", "u=0, i")
		}
	}
}

func (st *StealthTransport) inspectResponseHeaders(resp *http.Response) {
	// Log suspicious response headers that might indicate detection
	server := resp.Header.Get("Server")
	if server != "" {
		wafServers := []string{"cloudflare", "akamai", "imperva", "incapsula", "f5", "sucuri"}
		serverLow := strings.ToLower(server)
		for _, waf := range wafServers {
			if strings.Contains(serverLow, waf) {
				logger.Debug("WAF detected in response",
					"waf", waf,
					"server", server,
					"status", resp.StatusCode)
				break
			}
		}
	}

	// Check for rate limit headers
	rateLimitRemaining := resp.Header.Get("X-RateLimit-Remaining")
	if rateLimitRemaining == "0" {
		logger.Warn("rate limit exhausted",
			"url", resp.Request.URL.String())
	}

	// Check for bot detection headers
	if resp.Header.Get("X-Bot-Detection") != "" ||
		resp.Header.Get("X-Block-Reason") != "" {
		logger.Warn("bot detection header found",
			"bot_detection", resp.Header.Get("X-Bot-Detection"),
			"block_reason", resp.Header.Get("X-Block-Reason"))
	}
}

// WrapReader wraps a response body reader to vary read patterns.
type StealthReader struct {
	inner io.Reader
	buf   *bufio.Reader
}

// NewStealthReader wraps an io.Reader with variable read chunk sizes.
func NewStealthReader(r io.Reader) *StealthReader {
	return &StealthReader{
		inner: r,
		buf:   bufio.NewReaderSize(r, 4096+rand.Intn(8192)),
	}
}

func (sr *StealthReader) Read(p []byte) (int, error) {
	// Vary the read size slightly to avoid consistent read patterns
	if len(p) > 1024 && rand.Intn(10) == 0 {
		readSize := 512 + rand.Intn(len(p)-512)
		return sr.buf.Read(p[:readSize])
	}
	return sr.buf.Read(p)
}

// ProxyMiddleware creates an HTTP proxy that adds stealth features.
type ProxyMiddleware struct {
	transport *StealthTransport
}

// NewProxyMiddleware creates a stealth proxy middleware.
func NewProxyMiddleware(cfg StealthConfig) *ProxyMiddleware {
	return &ProxyMiddleware{
		transport: NewStealthTransport(cfg),
	}
}

// Stats returns stealth transport statistics.
func (st *StealthTransport) Stats() map[string]interface{} {
	info := st.GetFingerprintInfo()
	innerStats := st.inner.Stats()
	for k, v := range innerStats {
		info[k] = v
	}
	return info
}
