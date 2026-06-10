package crawler

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

// CaptchaHandler detects and handles CAPTCHA/anti-bot challenges.
type CaptchaHandler struct {
	mu            sync.RWMutex
	detectionRules []CaptchaRule
	stats         CaptchaStats
	cooldown      time.Duration // cooldown after detection
	lastDetection map[string]time.Time
}

// CaptchaRule defines a CAPTCHA detection rule.
type CaptchaRule struct {
	Name        string
	Platform    string // "all" or specific platform
	Type        string // "redirect", "body_match", "status_code", "header"
	Pattern     string // regex or keyword
	Description string
	Action      string // "pause", "rotate_session", "rotate_proxy", "skip", "retry"
}

// CaptchaResult holds the result of a CAPTCHA detection check.
type CaptchaResult struct {
	Detected   bool
	Type       string
	Rule       string
	Confidence float64 // 0.0 - 1.0
	Action     string
	Message    string
}

// CaptchaStats tracks CAPTCHA detection statistics.
type CaptchaStats struct {
	TotalChecks   int64
	TotalDetected int64
	ByPlatform    map[string]int64
	ByType        map[string]int64
	LastDetection time.Time
}

// CaptchaConfig holds configuration for CAPTCHA handling.
type CaptchaConfig struct {
	CooldownDuration time.Duration // wait after detection before retry
	MaxDetections    int           // max detections before giving up
	AutoRotateProxy  bool          // auto-rotate proxy on detection
	AutoRotateCookie bool          // auto-clear cookies on detection
}

// DefaultCaptchaConfig returns a safe default config.
func DefaultCaptchaConfig() CaptchaConfig {
	return CaptchaConfig{
		CooldownDuration: 5 * time.Minute,
		MaxDetections:    3,
		AutoRotateProxy:  true,
		AutoRotateCookie: true,
	}
}

// NewCaptchaHandler creates a CAPTCHA handler with built-in detection rules.
func NewCaptchaHandler() *CaptchaHandler {
	ch := &CaptchaHandler{
		detectionRules: buildCaptchaRules(),
		lastDetection:  make(map[string]time.Time),
	}
	ch.stats.ByPlatform = make(map[string]int64)
	ch.stats.ByType = make(map[string]int64)
	ch.cooldown = 5 * time.Minute
	return ch
}

// CheckResponse examines an HTTP response for CAPTCHA/anti-bot challenges.
func (ch *CaptchaHandler) CheckResponse(statusCode int, body []byte, headers map[string][]string, url string) CaptchaResult {
	ch.mu.Lock()
	ch.stats.TotalChecks++
	ch.mu.Unlock()

	bodyStr := string(body)

	// High-confidence indicators (definitely a CAPTCHA)
	highConfPatterns := []struct {
		pattern string
		cType   string
	}{
		// Universal CAPTCHA systems
		{`(?i)captcha`, "captcha_form"},
		{`(?i)recaptcha`, "recaptcha"},
		{`(?i)hcaptcha`, "hcaptcha"},
		{`(?i)turnstile`, "turnstile"},
		{`(?i)geetest`, "geetest"},
		{`(?i)滑块验证`, "slider_captcha"},
		{`(?i)请完成验证`, "verification_required"},
		{`(?i)验证码`, "captcha_form"},
		{`(?i)安全验证`, "security_verification"},

		// Cloudflare
		{`(?i)cf-browser-verification`, "cloudflare"},
		{`(?i)cf_chl_opt`, "cloudflare"},
		{`(?i)Checking your browser`, "cloudflare"},
		{`(?i)Attention Required`, "cloudflare"},
		{`(?i)cloudflare.*challenge`, "cloudflare"},

		// PerimeterX / HUMAN
		{`(?i)px-captcha`, "perimeterx"},
		{`(?i)_px`, "perimeterx"},
		{`(?i)block.*automation`, "perimeterx"},

		// Akamai
		{`(?i)akamai.*bmp`, "akamai"},
		{`(?i)AkamaiGHost`, "akamai"},

		// DataDome
		{`(?i)datadome`, "datadome"},

		// Imperva/Incapsula
		{`(?i)incapsula`, "imperva"},
		{`(?i)_incap_`, "imperva"},

		// Generic anti-bot
		{`(?i)access.denied`, "access_denied"},
		{`(?i)blocked`, "blocked"},
		{`(?i)too.many.requests`, "rate_limited"},
		{`(?i)request.blocked`, "blocked"},
		{`(?i)suspicious.activity`, "suspicious"},
		{`(?i)unusual.traffic`, "suspicious"},
	}

	for _, hp := range highConfPatterns {
		matched, _ := regexp.MatchString(hp.pattern, bodyStr)
		if matched {
			ch.recordDetection(hp.cType, url)
			return CaptchaResult{
				Detected:   true,
				Type:       hp.cType,
				Confidence: 0.9,
				Action:     ch.decideAction(hp.cType, statusCode),
				Message:    fmt.Sprintf("Detected %s in response body", hp.cType),
			}
		}
	}

	// Status code based detection
	if statusCode == 403 {
		// Check if it's a real 403 or anti-bot
		if strings.Contains(bodyStr, "captcha") || strings.Contains(bodyStr, "verify") ||
			strings.Contains(bodyStr, "blocked") || strings.Contains(bodyStr, "denied") {
			ch.recordDetection("http_403_antibot", url)
			return CaptchaResult{
				Detected:   true,
				Type:       "http_403_antibot",
				Confidence: 0.85,
				Action:     "rotate_session",
				Message:    "403 with anti-bot content",
			}
		}
	}

	if statusCode == 503 {
		// Service unavailable often means WAF challenge
		if strings.Contains(bodyStr, "challenge") || strings.Contains(bodyStr, "checking") {
			ch.recordDetection("http_503_challenge", url)
			return CaptchaResult{
				Detected:   true,
				Type:       "http_503_challenge",
				Confidence: 0.8,
				Action:     "pause",
				Message:    "503 with challenge content",
			}
		}
	}

	// Redirect detection (many platforms redirect to captcha page)
	if statusCode == 302 || statusCode == 301 {
		location := getHeader(headers, "Location")
		captchaPaths := []string{"captcha", "verify", "login", "check", "challenge", "forbidden", "deny"}
		for _, cp := range captchaPaths {
			if strings.Contains(strings.ToLower(location), cp) {
				ch.recordDetection("redirect_captcha", url)
				return CaptchaResult{
					Detected:   true,
					Type:       "redirect_captcha",
					Confidence: 0.75,
					Action:     "skip",
					Message:    fmt.Sprintf("Redirect to captcha: %s", location),
				}
			}
		}
	}

	// Low-confidence indicators (might be normal)
	lowConfPatterns := []struct {
		pattern string
		cType   string
	}{
		{`(?i)please.wait`, "loading_delay"},
		{`(?i)loading`, "loading_delay"},
		{`(?i)javascript.required`, "js_required"},
		{`(?i)enable.javascript`, "js_required"},
		{`(?i)browser.not.supported`, "browser_check"},
	}

	for _, lp := range lowConfPatterns {
		matched, _ := regexp.MatchString(lp.pattern, bodyStr)
		if matched && (statusCode >= 400 || len(bodyStr) < 500) {
			// Only flag if also error status or suspiciously short body
			ch.recordDetection(lp.cType, url)
			return CaptchaResult{
				Detected:   true,
				Type:       lp.cType,
				Confidence: 0.5,
				Action:     "retry",
				Message:    fmt.Sprintf("Possible %s detected", lp.cType),
			}
		}
	}

	// Very short body when expecting content might indicate a block
	if len(bodyStr) < 200 && statusCode == 200 {
		if strings.Contains(strings.ToLower(bodyStr), "error") ||
			strings.Contains(strings.ToLower(bodyStr), "block") {
			ch.recordDetection("short_response", url)
			return CaptchaResult{
				Detected:   true,
				Type:       "short_response",
				Confidence: 0.6,
				Action:     "retry",
				Message:    "Suspiciously short response",
			}
		}
	}

	return CaptchaResult{Detected: false}
}

// IsInCooldown returns true if a domain is in CAPTCHA cooldown.
func (ch *CaptchaHandler) IsInCooldown(domain string) bool {
	ch.mu.RLock()
	defer ch.mu.RUnlock()
	if lastTime, ok := ch.lastDetection[domain]; ok {
		return time.Since(lastTime) < ch.cooldown
	}
	return false
}

// GetStats returns CAPTCHA detection statistics.
func (ch *CaptchaHandler) GetStats() CaptchaStats {
	ch.mu.RLock()
	defer ch.mu.RUnlock()
	return ch.stats
}

// SetCooldown adjusts the cooldown duration.
func (ch *CaptchaHandler) SetCooldown(d time.Duration) {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	ch.cooldown = d
}

// HandleDetection takes action based on a CAPTCHA detection result.
func (ch *CaptchaHandler) HandleDetection(ctx context.Context, result CaptchaResult,
	proxyRotator *ProxyRotator, sessionMgr *SessionManager, domain string) error {

	logger.Warn("captcha detected",
		"type", result.Type,
		"confidence", result.Confidence,
		"action", result.Action,
		"domain", domain)

	switch result.Action {
	case "pause":
		waitTime := ch.cooldown
		logger.Info("captcha cooldown", "duration", waitTime)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(waitTime):
			return nil
		}

	case "rotate_session":
		if sessionMgr != nil {
			sessionMgr.Rotate(domain)
			logger.Info("rotated session due to captcha", "domain", domain)
		}
		// Also add a short cooldown
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(30 * time.Second):
		}

	case "rotate_proxy":
		if proxyRotator != nil {
			// Mark current proxy as failed
			proxyRotator.MarkFailed(domain)
			logger.Info("rotated proxy due to captcha", "domain", domain)
		}

	case "skip":
		return fmt.Errorf("captcha detected (%s), skipping", result.Type)

	case "retry":
		// Just wait a bit and let the caller retry
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(10+rand.Intn(30)) * time.Second):
		}
	}

	return nil
}

func (ch *CaptchaHandler) recordDetection(captchaType, url string) {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	ch.stats.TotalDetected++
	ch.stats.LastDetection = time.Now()
	ch.stats.ByType[captchaType]++

	// Extract domain
	parts := strings.SplitN(url, "/", 4)
	if len(parts) >= 3 {
		domain := parts[2]
		ch.stats.ByPlatform[domain]++
		ch.lastDetection[domain] = time.Now()
	}
}

func buildCaptchaRules() []CaptchaRule {
	return []CaptchaRule{
		{Name: "cloudflare_js", Platform: "all", Type: "body_match", Pattern: `cf-browser-verification`,
			Description: "Cloudflare JS challenge", Action: "pause"},
		{Name: "recaptcha", Platform: "all", Type: "body_match", Pattern: `recaptcha`,
			Description: "reCAPTCHA challenge", Action: "rotate_session"},
		{Name: "slider_cn", Platform: "taobao", Type: "body_match", Pattern: `滑块验证`,
			Description: "Chinese slider CAPTCHA", Action: "rotate_session"},
		{Name: "jd_verify", Platform: "jd", Type: "body_match", Pattern: `请完成验证`,
			Description: "JD verification", Action: "rotate_session"},
		{Name: "amazon_captcha", Platform: "amazon", Type: "body_match", Pattern: `captcha`,
			Description: "Amazon CAPTCHA", Action: "rotate_proxy"},
		{Name: "generic_block", Platform: "all", Type: "status_code", Pattern: "403",
			Description: "HTTP 403 block", Action: "rotate_session"},
	}
}

func getHeader(headers map[string][]string, key string) string {
	key = strings.ToLower(key)
	for k, v := range headers {
		if strings.ToLower(k) == key && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}
