package crawler

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Dedup prevents re-crawling the same URL within a configurable TTL.
type Dedup struct {
	mu      sync.RWMutex
	visited map[string]time.Time // fingerprint -> expiry time
	ttl     time.Duration
}

// NewDedup creates a dedup checker with the given TTL.
func NewDedup(ttl time.Duration) *Dedup {
	d := &Dedup{
		visited: make(map[string]time.Time),
		ttl:     ttl,
	}
	go d.cleanupLoop()
	return d
}

// IsVisited returns true if the URL was already crawled within TTL.
func (d *Dedup) IsVisited(rawURL string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	fp := fingerprintURL(rawURL)
	if expiry, ok := d.visited[fp]; ok {
		return time.Now().Before(expiry)
	}
	return false
}

// MarkVisited records a URL as crawled.
func (d *Dedup) MarkVisited(rawURL string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.visited[fingerprintURL(rawURL)] = time.Now().Add(d.ttl)
}

// ShouldCrawl returns true if the URL has not been visited yet (and marks it).
func (d *Dedup) ShouldCrawl(rawURL string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	fp := fingerprintURL(rawURL)
	if expiry, ok := d.visited[fp]; ok {
		if time.Now().Before(expiry) {
			return false
		}
	}
	d.visited[fp] = time.Now().Add(d.ttl)
	return true
}

// Stats returns dedup statistics.
func (d *Dedup) Stats() map[string]interface{} {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return map[string]interface{}{
		"total": len(d.visited),
		"ttl":   d.ttl.String(),
	}
}

// Reset clears all visited records.
func (d *Dedup) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.visited = make(map[string]time.Time)
}

func (d *Dedup) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		d.mu.Lock()
		now := time.Now()
		for fp, expiry := range d.visited {
			if now.After(expiry) {
				delete(d.visited, fp)
			}
		}
		d.mu.Unlock()
	}
}

// fingerprintURL normalizes and hashes a URL for deduplication.
func fingerprintURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return hashString(rawURL)
	}
	// Normalize: lowercase host, remove tracking params
	host := strings.ToLower(u.Host)
	path := u.Path

	// Remove common tracking parameters
	q := u.Query()
	for _, key := range []string{"utm_source", "utm_medium", "utm_campaign", "utm_term",
		"utm_content", "spm", "scm", "pvid", "ref", "ref_", "source", "_at_"} {
		q.Del(key)
	}
	normalized := host + path + "?" + q.Encode()
	return hashString(normalized)
}

func hashString(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:16])
}
