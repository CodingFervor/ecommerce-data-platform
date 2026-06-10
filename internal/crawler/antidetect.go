package crawler

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

// AntiDetect is the unified anti-detection coordinator that integrates all subsystems.
// It orchestrates browser fingerprints, behavior simulation, session management,
// CAPTCHA handling, and stealth transport to present a convincing human identity.
type AntiDetect struct {
	mu sync.RWMutex

	// Subsystems
	profiles    *BrowserProfilePool
	behavior    *BehaviorSimulator
	captcha     *CaptchaHandler
	sessions    *SessionManager
	transport   *StealthTransport

	// Configuration
	config      AntiDetectConfig
	enabled     bool

	// State
	totalRequests   int64
	blockedRequests int64
	lastRotation    time.Time
	domainBlacklist map[string]time.Time // domains currently blocked
}

// AntiDetectConfig holds the complete anti-detection configuration.
type AntiDetectConfig struct {
	// Mode: "stealth" (maximum protection), "normal" (balanced), "fast" (minimal)
	Mode string

	// Behavior settings
	RequestsPerHour int // target request rate
	JitterPercent   int // timing variation 0-100
	SimulateReading bool
	SimulateTyping  bool

	// Session settings
	MaxSessionAge    time.Duration // rotate session after this duration
	MaxSessionReqs   int           // rotate session after this many requests

	// Proxy settings
	ProxyFn func(*http.Request) (*url.URL, error)

	// Captcha settings
	CaptchaCooldown time.Duration
	MaxCaptchaHits  int

	// Feature flags
	EnableTLSFingerprint bool
	EnableHTTP2          bool
	EnableSessionRotation bool
	EnableBehaviorSim    bool
	EnableCaptchaDetect  bool
	EnableRefererChain   bool
	EnableCookieSeeding  bool
	EnableHeaderVariation bool

	// Domain-specific overrides
	DomainRules map[string]DomainRule
}

// DomainRule holds per-domain anti-detection rules.
type DomainRule struct {
	RequestsPerHour    int
	MinDelay           time.Duration
	MaxDelay           time.Duration
	RequiredHeaders    map[string]string
	ForbiddenHeaders   []string
	CaptchaCooldown    time.Duration
	MaxRequestsPerSess int
}

// DefaultAntiDetectConfig returns a safe default configuration.
func DefaultAntiDetectConfig() AntiDetectConfig {
	return AntiDetectConfig{
		Mode:                 "normal",
		RequestsPerHour:      200,
		JitterPercent:        30,
		SimulateReading:      true,
		SimulateTyping:       true,
		MaxSessionAge:        30 * time.Minute,
		MaxSessionReqs:       80,
		CaptchaCooldown:      5 * time.Minute,
		MaxCaptchaHits:       3,
		EnableTLSFingerprint: true,
		EnableHTTP2:          true,
		EnableSessionRotation: true,
		EnableBehaviorSim:    true,
		EnableCaptchaDetect:  true,
		EnableRefererChain:   true,
		EnableCookieSeeding:  true,
		EnableHeaderVariation: true,
		DomainRules:          make(map[string]DomainRule),
	}
}

// StealthConfig returns maximum protection configuration.
func StealthAntiDetectConfig() AntiDetectConfig {
	cfg := DefaultAntiDetectConfig()
	cfg.Mode = "stealth"
	cfg.RequestsPerHour = 60
	cfg.JitterPercent = 50
	cfg.MaxSessionAge = 15 * time.Minute
	cfg.MaxSessionReqs = 30
	cfg.CaptchaCooldown = 10 * time.Minute
	return cfg
}

// FastConfig returns minimal protection for speed-critical tasks.
func FastAntiDetectConfig() AntiDetectConfig {
	cfg := DefaultAntiDetectConfig()
	cfg.Mode = "fast"
	cfg.RequestsPerHour = 1000
	cfg.JitterPercent = 10
	cfg.MaxSessionAge = 2 * time.Hour
	cfg.MaxSessionReqs = 500
	cfg.EnableBehaviorSim = false
	cfg.EnableRefererChain = false
	cfg.EnableCookieSeeding = false
	return cfg
}

// NewAntiDetect creates the anti-detection coordinator.
func NewAntiDetect(cfg AntiDetectConfig) *AntiDetect {
	ad := &AntiDetect{
		config:          cfg,
		enabled:         true,
		domainBlacklist: make(map[string]time.Time),
		lastRotation:    time.Now(),
	}

	// Initialize subsystems
	ad.profiles = NewBrowserProfilePool()

	ad.behavior = NewBehaviorSimulator(BehaviorConfig{
		Mode:            cfg.Mode,
		RequestsPerHour: cfg.RequestsPerHour,
		JitterPercent:   cfg.JitterPercent,
		SimulateReading: cfg.SimulateReading,
		SimulateTyping:  cfg.SimulateTyping,
	})

	ad.captcha = NewCaptchaHandler()
	if cfg.CaptchaCooldown > 0 {
		ad.captcha.SetCooldown(cfg.CaptchaCooldown)
	}

	ad.sessions = NewSessionManager(SessionConfig{
		MaxSessionAge: cfg.MaxSessionAge,
		MaxRequests:   cfg.MaxSessionReqs,
		ProfilePool:   ad.profiles,
	})

	// Initial transport with random profile
	initialProfile := ad.profiles.Random()
	ad.transport = NewStealthTransport(StealthConfig{
		Profile:       initialProfile,
		ProxyFn:       cfg.ProxyFn,
		EnableHTTP2:   cfg.EnableHTTP2,
		MaxPoolSize:   initialProfile.MaxConnectionsHost,
	})

	// Set initial profile for behavior
	ad.behavior.SetProfile(initialProfile)

	// Set up platform-specific domain rules
	ad.setupDefaultDomainRules()

	logger.Info("anti-detect system initialized",
		"mode", cfg.Mode,
		"profiles", len(ad.profiles.All()),
		"requests_per_hour", cfg.RequestsPerHour)

	return ad
}

// PrepareRequest prepares an HTTP request with all anti-detection measures applied.
// This should be called before each request to apply the correct fingerprint and session.
func (ad *AntiDetect) PrepareRequest(ctx context.Context, rawURL string, req *Request) error {
	if !ad.enabled {
		return nil
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("parse URL: %w", err)
	}
	domain := parsedURL.Host

	// 1. Check domain blacklist (recently blocked)
	if ad.isDomainBlacklisted(domain) {
		return fmt.Errorf("domain %s is temporarily blacklisted", domain)
	}

	// 2. Apply behavior delay (human-like timing)
	if ad.config.EnableBehaviorSim {
		if err := ad.behavior.PreRequestDelay(ctx, rawURL); err != nil {
			return err
		}
	}

	// 3. Check if session needs rotation
	if ad.config.EnableSessionRotation && ad.behavior.ShouldRotateSession() {
		ad.rotateEverything(domain)
	}

	// 4. Check if we need a break
	if ad.config.EnableBehaviorSim && ad.behavior.ShouldTakeBreak() {
		if err := ad.behavior.TakeBreak(ctx); err != nil {
			return err
		}
	}

	// 5. Get session and apply headers
	session := ad.sessions.GetSession(domain)
	if session != nil && session.Profile != nil {
		// Build headers map to apply
		headerFn := func(key, value string) {
			if req.Headers == nil {
				req.Headers = make(map[string]string)
			}
			req.Headers[key] = value
		}
		session.Profile.ApplyHeaders(headerFn)

		// Apply session-aware headers
		ad.sessions.ApplySessionHeaders(domain, headerFn, "html")

		// Set referer
		if ad.config.EnableRefererChain {
			referer := ad.sessions.BuildReferer(domain, rawURL)
			if referer != "" {
				headerFn("Referer", referer)
			}
		}

		// Update transport fingerprint to match session profile
		if ad.config.EnableTLSFingerprint {
			ad.transport.UpdateProfile(session.Profile)
		}
	}

	// 6. Apply cookies from session
	if session != nil && session.CookieJar != nil {
		cookies := session.CookieJar.Cookies(rawURL)
		if len(cookies) > 0 {
			req.Cookies = append(req.Cookies, cookies...)
		}
	}

	// 7. Apply domain-specific rules
	ad.applyDomainRules(domain, req)

	// 8. Add random variation to headers
	if ad.config.EnableHeaderVariation {
		ad.addHeaderVariation(req)
	}

	// 9. Record the visit in session
	if ad.config.EnableRefererChain {
		ad.sessions.RecordVisit(domain, rawURL)
	}

	atomic.AddInt64(&ad.totalRequests, 1)
	return nil
}

// ProcessResponse examines the response for anti-bot signals and takes action.
func (ad *AntiDetect) ProcessResponse(ctx context.Context, resp *Response, rawURL string) error {
	if !ad.enabled {
		return nil
	}

	parsedURL, _ := url.Parse(rawURL)
	domain := parsedURL.Host

	// 1. Store response cookies in session
	if ad.config.EnableSessionRotation && resp.Headers != nil {
		cookies := readResponseCookies(resp)
		if len(cookies) > 0 {
			ad.sessions.SetCookies(rawURL, cookies)
		}
	}

	// 2. Record request for behavior tracking
	ad.behavior.RecordRequest(rawURL, resp.Duration, resp.StatusCode)

	// 3. Detect CAPTCHAs and anti-bot challenges
	if ad.config.EnableCaptchaDetect {
		result := ad.captcha.CheckResponse(
			resp.StatusCode,
			resp.Body,
			normalizeHeaders(resp.Headers),
			rawURL,
		)

		if result.Detected {
			atomic.AddInt64(&ad.blockedRequests, 1)

			// Blacklist domain temporarily
			if result.Confidence >= 0.8 {
				ad.blacklistDomain(domain, ad.config.CaptchaCooldown)
			}

			// Handle the detection (rotate, pause, etc.)
			var proxyRotator *ProxyRotator // nil if not using proxy rotation
			err := ad.captcha.HandleDetection(ctx, result, proxyRotator, ad.sessions, domain)
			if err != nil {
				return err
			}

			// Return an error so the caller can retry
			return &AntiBlockError{
				Type:       result.Type,
				Confidence: result.Confidence,
				Domain:     domain,
				Action:     result.Action,
				Message:    result.Message,
			}
		}
	}

	// 4. Post-page delay (simulate reading)
	if ad.config.EnableBehaviorSim && ad.config.SimulateReading {
		if err := ad.behavior.PostPageDelay(ctx, len(resp.Body)); err != nil {
			return err
		}
	}

	return nil
}

// GetTransport returns the stealth HTTP transport for use by the Engine.
func (ad *AntiDetect) GetTransport() http.RoundTripper {
	return ad.transport
}

// Rotate forces a complete identity rotation (new profile, session, cookies).
func (ad *AntiDetect) Rotate(domain string) {
	ad.rotateEverything(domain)
}

// RotateAll rotates all sessions and gets a new identity.
func (ad *AntiDetect) RotateAll() {
	ad.sessions.RotateAll()
	newProfile := ad.profiles.Random()
	ad.transport.UpdateProfile(newProfile)
	ad.behavior.SetProfile(newProfile)
	ad.behavior.ResetSession()
	ad.lastRotation = time.Now()
	logger.Info("full identity rotation completed", "new_profile", newProfile.Name)
}

// Stats returns comprehensive anti-detection statistics.
func (ad *AntiDetect) Stats() map[string]interface{} {
	ad.mu.RLock()
	defer ad.mu.RUnlock()

	stats := map[string]interface{}{
		"enabled":         ad.enabled,
		"mode":            ad.config.Mode,
		"total_requests":  atomic.LoadInt64(&ad.totalRequests),
		"blocked_requests": atomic.LoadInt64(&ad.blockedRequests),
		"last_rotation":   ad.lastRotation.Format(time.RFC3339),
		"blacklisted_domains": len(ad.domainBlacklist),
	}

	if ad.behavior != nil {
		stats["behavior"] = ad.behavior.Stats()
	}
	if ad.sessions != nil {
		stats["sessions"] = ad.sessions.Stats()
	}
	if ad.captcha != nil {
		captchaStats := ad.captcha.GetStats()
		stats["captcha_total_checks"] = captchaStats.TotalChecks
		stats["captcha_total_detected"] = captchaStats.TotalDetected
	}
	if ad.transport != nil {
		stats["transport"] = ad.transport.GetFingerprintInfo()
	}

	return stats
}

// SetEnabled enables or disables anti-detection.
func (ad *AntiDetect) SetEnabled(enabled bool) {
	ad.mu.Lock()
	defer ad.mu.Unlock()
	ad.enabled = enabled
}

// IsEnabled returns whether anti-detection is active.
func (ad *AntiDetect) IsEnabled() bool {
	ad.mu.RLock()
	defer ad.mu.RUnlock()
	return ad.enabled
}

// AddDomainRule adds a custom rule for a specific domain.
func (ad *AntiDetect) AddDomainRule(domain string, rule DomainRule) {
	ad.mu.Lock()
	defer ad.mu.Unlock()
	ad.config.DomainRules[domain] = rule
}

// internal helpers

func (ad *AntiDetect) rotateEverything(domain string) {
	ad.mu.Lock()
	defer ad.mu.Unlock()

	// Rotate session
	newSession := ad.sessions.Rotate(domain)
	if newSession != nil {
		// Update transport to match new session profile
		ad.transport.UpdateProfile(newSession.Profile)
		ad.behavior.SetProfile(newSession.Profile)
	}

	ad.behavior.ResetSession()
	ad.lastRotation = time.Now()

	logger.Info("identity rotated", "domain", domain,
		"new_profile", newSession.Profile.Name)
}

func (ad *AntiDetect) isDomainBlacklisted(domain string) bool {
	ad.mu.RLock()
	defer ad.mu.RUnlock()

	if t, ok := ad.domainBlacklist[domain]; ok {
		if time.Since(t) < ad.config.CaptchaCooldown {
			return true
		}
		delete(ad.domainBlacklist, domain)
	}
	return false
}

func (ad *AntiDetect) blacklistDomain(domain string, duration time.Duration) {
	ad.mu.Lock()
	defer ad.mu.Unlock()
	ad.domainBlacklist[domain] = time.Now()
	logger.Warn("domain blacklisted", "domain", domain, "duration", duration)
}

func (ad *AntiDetect) applyDomainRules(domain string, req *Request) {
	ad.mu.RLock()
	rules, exists := ad.config.DomainRules[domain]
	ad.mu.RUnlock()

	if !exists {
		return
	}

	// Apply required headers
	for k, v := range rules.RequiredHeaders {
		if req.Headers == nil {
			req.Headers = make(map[string]string)
		}
		req.Headers[k] = v
	}

	// Remove forbidden headers
	for _, h := range rules.ForbiddenHeaders {
		delete(req.Headers, h)
	}
}

func (ad *AntiDetect) addHeaderVariation(req *Request) {
	if req.Headers == nil {
		req.Headers = make(map[string]string)
	}

	// Randomly add or vary headers that real browsers change
	variations := []func(){
		func() {
			// DNT (Do Not Track) - some browsers send, some don't
			if rand.Intn(3) == 0 {
				req.Headers["DNT"] = "1"
			}
		},
		func() {
			// Sec-Ch-Ua-Full-Version-List (Chrome 125+)
			if rand.Intn(5) == 0 {
				req.Headers["Sec-Ch-Ua-Full-Version-List"] =
					`"Google Chrome";v="125.0.6422.113", "Chromium";v="125.0.6422.113", "Not.A/Brand";v="24.0.0.0"`
			}
		},
		func() {
			// Downlink (Network Information API hint)
			if rand.Intn(4) == 0 {
				speeds := []string{"1.4", "2.3", "5.6", "10", "1.65", "3.4"}
				req.Headers["Downlink"] = speeds[rand.Intn(len(speeds))]
			}
		},
		func() {
			// Viewport-Width (some mobile browsers)
			if rand.Intn(10) == 0 {
				widths := []string{"320", "375", "414", "768", "1024"}
				req.Headers["Viewport-Width"] = widths[rand.Intn(len(widths))]
			}
		},
	}

	// Apply random subset of variations
	for _, v := range variations {
		if rand.Intn(3) == 0 {
			v()
		}
	}
}

func (ad *AntiDetect) setupDefaultDomainRules() {
	rules := map[string]DomainRule{
		"taobao.com": {
			RequestsPerHour:    100,
			MinDelay:           3 * time.Second,
			MaxDelay:           10 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    10 * time.Minute,
			MaxRequestsPerSess: 30,
		},
		"jd.com": {
			RequestsPerHour:    120,
			MinDelay:           2 * time.Second,
			MaxDelay:           8 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    8 * time.Minute,
			MaxRequestsPerSess: 40,
		},
		"amazon.com": {
			RequestsPerHour:    80,
			MinDelay:           4 * time.Second,
			MaxDelay:           12 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    15 * time.Minute,
			MaxRequestsPerSess: 25,
		},
		"pinduoduo.com": {
			RequestsPerHour:    80,
			MinDelay:           3 * time.Second,
			MaxDelay:           10 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    8 * time.Minute,
			MaxRequestsPerSess: 30,
		},
		"1688.com": {
			RequestsPerHour:    60,
			MinDelay:           5 * time.Second,
			MaxDelay:           15 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    10 * time.Minute,
			MaxRequestsPerSess: 20,
		},
		"shopee.com": {
			RequestsPerHour:    150,
			MinDelay:           2 * time.Second,
			MaxDelay:           6 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    5 * time.Minute,
			MaxRequestsPerSess: 50,
		},
		"ebay.com": {
			RequestsPerHour:    100,
			MinDelay:           3 * time.Second,
			MaxDelay:           8 * time.Second,
			RequiredHeaders:    map[string]string{},
			CaptchaCooldown:    10 * time.Minute,
			MaxRequestsPerSess: 35,
		},
	}

	for domain, rule := range rules {
		ad.config.DomainRules[domain] = rule
	}
}

func readResponseCookies(resp *Response) []*http.Cookie {
	if resp.Headers == nil {
		return nil
	}
	var cookies []*http.Cookie
	for key, values := range resp.Headers {
		if strings.ToLower(key) == "set-cookie" {
			for _, v := range values {
				parts := strings.SplitN(v, "=", 2)
				if len(parts) == 2 {
					cookie := &http.Cookie{
						Name:  strings.TrimSpace(parts[0]),
						Value: strings.TrimSpace(strings.Split(parts[1], ";")[0]),
					}
					cookies = append(cookies, cookie)
				}
			}
		}
	}
	return cookies
}

func normalizeHeaders(h http.Header) map[string][]string {
	if h == nil {
		return nil
	}
	result := make(map[string][]string)
	for k, v := range h {
		result[k] = v
	}
	return result
}

// AntiBlockError represents an anti-bot detection event.
type AntiBlockError struct {
	Type       string
	Confidence float64
	Domain     string
	Action     string
	Message    string
}

func (e *AntiBlockError) Error() string {
	return fmt.Sprintf("anti-block [%s] on %s: %s (confidence: %.1f)", e.Type, e.Domain, e.Message, e.Confidence)
}

// IsAntiBlockError checks if an error is an anti-block detection.
func IsAntiBlockError(err error) bool {
	_, ok := err.(*AntiBlockError)
	return ok
}
