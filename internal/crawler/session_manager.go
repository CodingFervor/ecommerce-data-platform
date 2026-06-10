package crawler

import (
	"fmt"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Session represents a browsing session with cookies and identity.
type Session struct {
	ID           string
	Profile      *BrowserProfile
	CookieJar    *CookieJar
	CreatedAt    time.Time
	LastUsedAt   time.Time
	RequestCount int
	MaxRequests  int // rotate after this many requests
	Domain       string
	RefererChain []string // tracks referer chain for realism
	IsActive     bool
}

// SessionManager manages multiple browsing sessions with rotation.
type SessionManager struct {
	mu          sync.RWMutex
	sessions    map[string]*Session // domain -> current session
	profilePool *BrowserProfilePool
	maxAge      time.Duration // max session age
	maxRequests int           // max requests per session
}

// SessionConfig holds session manager configuration.
type SessionConfig struct {
	MaxSessionAge    time.Duration // default: 30 minutes
	MaxRequests      int           // default: 80
	ProfilePool      *BrowserProfilePool
}

// NewSessionManager creates a session manager.
func NewSessionManager(cfg SessionConfig) *SessionManager {
	if cfg.ProfilePool == nil {
		cfg.ProfilePool = NewBrowserProfilePool()
	}
	if cfg.MaxSessionAge == 0 {
		cfg.MaxSessionAge = 30 * time.Minute
	}
	if cfg.MaxRequests == 0 {
		cfg.MaxRequests = 80
	}

	return &SessionManager{
		sessions:    make(map[string]*Session),
		profilePool: cfg.ProfilePool,
		maxAge:      cfg.MaxSessionAge,
		maxRequests: cfg.MaxRequests,
	}
}

// GetSession returns the current session for a domain, creating one if needed.
func (sm *SessionManager) GetSession(domain string) *Session {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	session, exists := sm.sessions[domain]

	// Create new session if needed
	if !exists || session == nil || !session.IsActive {
		session = sm.createNewSession(domain)
		sm.sessions[domain] = session
		return session
	}

	// Check if session needs rotation
	if sm.needsRotation(session) {
		session = sm.createNewSession(domain)
		sm.sessions[domain] = session
		return session
	}

	session.LastUsedAt = time.Now()
	return session
}

// Rotate forces creation of a new session for the given domain.
func (sm *SessionManager) Rotate(domain string) *Session {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// Clear old session cookies
	if old, exists := sm.sessions[domain]; exists && old.CookieJar != nil {
		old.CookieJar.Clear()
		old.IsActive = false
	}

	session := sm.createNewSession(domain)
	sm.sessions[domain] = session
	return session
}

// RotateAll rotates all sessions.
func (sm *SessionManager) RotateAll() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	for domain, old := range sm.sessions {
		if old.CookieJar != nil {
			old.CookieJar.Clear()
		}
		old.IsActive = false
		sm.sessions[domain] = sm.createNewSession(domain)
	}
}

// GetCookies returns cookies for a domain's session.
func (sm *SessionManager) GetCookies(rawURL string) []*http.Cookie {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	session := sm.GetSession(u.Host)
	if session == nil || session.CookieJar == nil {
		return nil
	}
	return session.CookieJar.Cookies(rawURL)
}

// SetCookies stores cookies for a domain's session.
func (sm *SessionManager) SetCookies(rawURL string, cookies []*http.Cookie) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return
	}
	session := sm.GetSession(u.Host)
	if session == nil || session.CookieJar == nil {
		return
	}
	session.CookieJar.SetCookies(rawURL, cookies)
}

// GetProfile returns the browser profile for a domain's session.
func (sm *SessionManager) GetProfile(domain string) *BrowserProfile {
	session := sm.GetSession(domain)
	if session == nil {
		return sm.profilePool.Random()
	}
	return session.Profile
}

// BuildReferer constructs a realistic referer for the given URL.
func (sm *SessionManager) BuildReferer(domain, targetURL string) string {
	session := sm.GetSession(domain)
	if session == nil {
		return buildBaseReferer(targetURL)
	}

	// First visit: no referer or search engine
	if len(session.RefererChain) == 0 {
		return session.Profile.BuildReferer(targetURL, "")
	}

	// Internal navigation: use last visited URL as referer
	lastURL := session.RefererChain[len(session.RefererChain)-1]

	// Sometimes (30%) use origin-only instead of full URL for privacy
	if rand.Intn(10) < 3 {
		u, err := url.Parse(lastURL)
		if err == nil {
			return u.Scheme + "://" + u.Host + "/"
		}
	}

	return lastURL
}

// RecordVisit records a URL visit in the session's referer chain.
func (sm *SessionManager) RecordVisit(domain, visitedURL string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	session, exists := sm.sessions[domain]
	if !exists {
		return
	}

	session.RefererChain = append(session.RefererChain, visitedURL)
	session.RequestCount++

	// Keep referer chain short (last 10)
	if len(session.RefererChain) > 10 {
		session.RefererChain = session.RefererChain[len(session.RefererChain)-10:]
	}
}

// ApplySessionHeaders applies all session-appropriate headers to a request.
func (sm *SessionManager) ApplySessionHeaders(domain string, setHeader func(string, string), resourceType string) {
	session := sm.GetSession(domain)
	if session == nil {
		return
	}

	profile := session.Profile

	// Apply base browser headers
	profile.ApplyHeaders(setHeader)

	// Override resource-type-specific Accept header
	if resourceType != "" {
		accept := profile.AcceptHeaders(resourceType)
		if accept != "" {
			setHeader("Accept", accept)
		}
	}

	// Set Connection header (vary between keep-alive and close)
	if rand.Intn(20) == 0 {
		setHeader("Connection", "close") // 5% close connection
	} else {
		setHeader("Connection", "keep-alive")
	}
}

// Stats returns session manager statistics.
func (sm *SessionManager) Stats() map[string]interface{} {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	activeCount := 0
	totalRequests := 0
	domains := make(map[string]interface{})
	for d, s := range sm.sessions {
		if s.IsActive {
			activeCount++
		}
		totalRequests += s.RequestCount
		domains[d] = map[string]interface{}{
			"requests":     s.RequestCount,
			"age":          time.Since(s.CreatedAt).String(),
			"active":       s.IsActive,
			"browser":      s.Profile.Name,
			"referer_depth": len(s.RefererChain),
		}
	}

	return map[string]interface{}{
		"active_sessions": activeCount,
		"total_requests":  totalRequests,
		"domains":         domains,
	}
}

// internal helpers

func (sm *SessionManager) createNewSession(domain string) *Session {
	profile := sm.profilePool.Random()
	session := &Session{
		ID:           generateSessionID(),
		Profile:      profile,
		CookieJar:    NewCookieJar(),
		CreatedAt:    time.Now(),
		LastUsedAt:   time.Now(),
		MaxRequests:  sm.maxRequests,
		Domain:       domain,
		RefererChain: make([]string, 0),
		IsActive:     true,
	}

	// Seed with realistic initial cookies for the domain
	sm.seedInitialCookies(session, domain)

	return session
}

func (sm *SessionManager) needsRotation(session *Session) bool {
	// Age-based rotation
	if time.Since(session.CreatedAt) > sm.maxAge {
		return true
	}

	// Request count based rotation
	if session.RequestCount >= session.MaxRequests {
		return true
	}

	// Session inactive
	if !session.IsActive {
		return true
	}

	return false
}

func (sm *SessionManager) seedInitialCookies(session *Session, domain string) {
	// Many sites set initial cookies on first visit
	now := time.Now()
	baseDomain := extractBaseDomain(domain)

	seedCookies := []*http.Cookie{
		{
			Name:     "_ga",
			Value:    fmt.Sprintf("GA1.2.%d.%d", rand.Int63n(999999999), now.Unix()),
			Domain:   baseDomain,
			Path:     "/",
			HttpOnly: false,
			Secure:   false,
		},
		{
			Name:     "_gid",
			Value:    fmt.Sprintf("GA1.2.%d.%d", rand.Int63n(999999999), now.Unix()),
			Domain:   baseDomain,
			Path:     "/",
			HttpOnly: false,
			Secure:   false,
		},
	}

	// Platform-specific seed cookies
	switch {
	case strings.Contains(domain, "taobao") || strings.Contains(domain, "tmall"):
		seedCookies = append(seedCookies, &http.Cookie{
			Name:  "cookie2",
			Value: fmt.Sprintf("%x", rand.Int63()),
		})
		seedCookies = append(seedCookies, &http.Cookie{
			Name:  "_m_h5_tk",
			Value: fmt.Sprintf("%x_%d", rand.Int63(), now.UnixMilli()),
		})
	case strings.Contains(domain, "jd"):
		seedCookies = append(seedCookies, &http.Cookie{
			Name:  "pinId",
			Value: fmt.Sprintf("pinId_%x", rand.Int63()),
		})
	case strings.Contains(domain, "amazon"):
		seedCookies = append(seedCookies, &http.Cookie{
			Name:  "session-id",
			Value: fmt.Sprintf("%d-%d", rand.Intn(999), rand.Int63n(999999999)),
		})
	case strings.Contains(domain, "pdd"):
		seedCookies = append(seedCookies, &http.Cookie{
			Name:  "PDDAccessToken",
			Value: fmt.Sprintf("AT%x", rand.Int63()),
		})
	}

	for _, c := range seedCookies {
		session.CookieJar.SetCookies("https://"+domain, []*http.Cookie{c})
	}
}

func generateSessionID() string {
	return fmt.Sprintf("sess_%x_%x", time.Now().UnixMilli(), rand.Int63n(999999))
}

func extractBaseDomain(domain string) string {
	parts := strings.Split(domain, ".")
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "." + parts[len(parts)-1]
	}
	return domain
}

func buildBaseReferer(targetURL string) string {
	u, err := url.Parse(targetURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/"
}
