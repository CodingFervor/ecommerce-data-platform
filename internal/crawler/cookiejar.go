package crawler

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sync"
)

// CookieJar wraps http.CookieJar with persistence and per-domain isolation.
type CookieJar struct {
	mu   sync.RWMutex
	jar  http.CookieJar
	domains map[string][]*http.Cookie
}

// NewCookieJar creates a new cookie jar.
func NewCookieJar() *CookieJar {
	jar, _ := cookiejar.New(nil)
	return &CookieJar{
		jar:     jar,
		domains: make(map[string][]*http.Cookie),
	}
}

// SetCookies sets cookies for the given URL.
func (cj *CookieJar) SetCookies(u string, cookies []*http.Cookie) {
	cj.mu.Lock()
	defer cj.mu.Unlock()
	cj.jar.SetCookies(mustParseURL(u), cookies)
	// Also store by domain
	domain := extractDomain(u)
	cj.domains[domain] = append(cj.domains[domain], cookies...)
}

// Cookies returns cookies for the given URL.
func (cj *CookieJar) Cookies(u string) []*http.Cookie {
	cj.mu.RLock()
	defer cj.mu.RUnlock()
	return cj.jar.Cookies(mustParseURL(u))
}

// GetDomainCookies returns all stored cookies for a domain.
func (cj *CookieJar) GetDomainCookies(domain string) []*http.Cookie {
	cj.mu.RLock()
	defer cj.mu.RUnlock()
	return cj.domains[domain]
}

// AllDomains returns all domains with stored cookies.
func (cj *CookieJar) AllDomains() []string {
	cj.mu.RLock()
	defer cj.mu.RUnlock()
	var domains []string
	for d := range cj.domains {
		domains = append(domains, d)
	}
	return domains
}

// Clear removes all cookies.
func (cj *CookieJar) Clear() {
	cj.mu.Lock()
	defer cj.mu.Unlock()
	cj.domains = make(map[string][]*http.Cookie)
}

func mustParseURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return &url.URL{Scheme: "http", Host: "localhost"}
	}
	return u
}

func extractDomain(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Host
}
