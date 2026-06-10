package crawler

import (
	"context"
	"database/sql"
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

// ProxyRotator manages proxy rotation with health tracking.
type ProxyRotator struct {
	mu         sync.RWMutex
	proxies    []*ProxyEntry
	roundRobin uint64
}

// ProxyEntry holds a single proxy with health stats.
type ProxyEntry struct {
	ID         int64
	Host       string
	Port       int
	Username   string
	Password   string
	Type       string // http, https, socks5
	Region     string
	Speed      int // ms
	FailCount  int
	TotalCount int
	SuccessRate float64
	LastUsed   time.Time
	LastCheck  time.Time
	Alive      bool
}

// NewProxyRotator creates a rotator from database rows.
func NewProxyRotator(db *sql.DB, groupID int64) (*ProxyRotator, error) {
	query := `SELECT id, host, port, username, password, type, region,
	          speed, fail_count, total_count, success_rate,
	          COALESCE(last_used_at, '1970-01-01'), COALESCE(last_check_at, '1970-01-01'),
	          CASE WHEN status = 'active' THEN true ELSE false END
	          FROM proxies WHERE group_id = $1 AND status = 'active'`
	rows, err := db.Query(query, groupID)
	if err != nil {
		return nil, fmt.Errorf("load proxies: %w", err)
	}
	defer rows.Close()

	var entries []*ProxyEntry
	for rows.Next() {
		p := &ProxyEntry{}
		if err := rows.Scan(&p.ID, &p.Host, &p.Port, &p.Username, &p.Password,
			&p.Type, &p.Region, &p.Speed, &p.FailCount, &p.TotalCount,
			&p.SuccessRate, &p.LastUsed, &p.LastCheck, &p.Alive); err != nil {
			continue
		}
		entries = append(entries, p)
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("no active proxies in group %d", groupID)
	}

	logger.Info("proxy rotator loaded", "count", len(entries), "group", groupID)
	return &ProxyRotator{proxies: entries}, nil
}

// Get returns the proxy URL for the given request based on rotation mode.
func (pr *ProxyRotator) Get(req *http.Request) (*url.URL, error) {
	pr.mu.RLock()
	defer pr.mu.RUnlock()

	alive := pr.aliveProxies()
	if len(alive) == 0 {
		return nil, fmt.Errorf("no alive proxies available")
	}

	// Weighted random selection based on success rate
	p := pr.weightedSelect(alive)
	if p == nil {
		p = alive[0]
	}

	p.TotalCount++
	p.LastUsed = time.Now()

	proxyURL := fmt.Sprintf("%s://%s:%d", p.Type, p.Host, p.Port)
	if p.Username != "" {
		proxyURL = fmt.Sprintf("%s://%s:%s@%s:%d", p.Type, p.Username, p.Password, p.Host, p.Port)
	}
	return url.Parse(proxyURL)
}

// aliveProxies returns only alive proxy entries.
func (pr *ProxyRotator) aliveProxies() []*ProxyEntry {
	var alive []*ProxyEntry
	for _, p := range pr.proxies {
		if p.Alive {
			alive = append(alive, p)
		}
	}
	return alive
}

// weightedSelect picks a proxy weighted by success rate (higher = more likely).
func (pr *ProxyRotator) weightedSelect(proxies []*ProxyEntry) *ProxyEntry {
	if len(proxies) == 0 {
		return nil
	}

	totalWeight := 0.0
	for _, p := range proxies {
		totalWeight += p.SuccessRate
	}
	if totalWeight == 0 {
		return proxies[rand.Intn(len(proxies))]
	}

	r := rand.Float64() * totalWeight
	cumulative := 0.0
	for _, p := range proxies {
		cumulative += p.SuccessRate
		if r <= cumulative {
			return p
		}
	}
	return proxies[len(proxies)-1]
}

// RoundRobin returns a proxy using round-robin.
func (pr *ProxyRotator) RoundRobin(req *http.Request) (*url.URL, error) {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	alive := pr.aliveProxies()
	if len(alive) == 0 {
		return nil, fmt.Errorf("no alive proxies")
	}

	idx := atomic.AddUint64(&pr.roundRobin, 1)
	p := alive[idx%uint64(len(alive))]
	p.TotalCount++
	p.LastUsed = time.Now()

	proxyURL := fmt.Sprintf("%s://%s:%d", p.Type, p.Host, p.Port)
	if p.Username != "" {
		proxyURL = fmt.Sprintf("%s://%s:%s@%s:%d", p.Type, p.Username, p.Password, p.Host, p.Port)
	}
	return url.Parse(proxyURL)
}

// MarkSuccess marks a proxy as successfully used.
func (pr *ProxyRotator) MarkSuccess(proxyAddr string) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	for _, p := range pr.proxies {
		if p.Host+":"+fmt.Sprintf("%d", p.Port) == proxyAddr {
			p.FailCount = 0
			p.Alive = true
			if p.TotalCount > 0 {
				p.SuccessRate = float64(p.TotalCount-p.FailCount) / float64(p.TotalCount) * 100
			}
			break
		}
	}
}

// MarkFailed marks a proxy as failed and disables it if threshold exceeded.
func (pr *ProxyRotator) MarkFailed(proxyAddr string) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	for _, p := range pr.proxies {
		addr := p.Host + ":" + fmt.Sprintf("%d", p.Port)
		if addr == proxyAddr {
			p.FailCount++
			p.TotalCount++
			if p.TotalCount > 0 {
				p.SuccessRate = float64(p.TotalCount-p.FailCount) / float64(p.TotalCount) * 100
			}
			if p.FailCount >= 5 {
				p.Alive = false
				logger.Warn("proxy disabled after 5 failures", "addr", addr)
			}
			break
		}
	}
}

// Stats returns statistics about the proxy pool.
func (pr *ProxyRotator) Stats() map[string]interface{} {
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	alive := len(pr.aliveProxies())
	return map[string]interface{}{
		"total":      len(pr.proxies),
		"alive":      alive,
		"dead":       len(pr.proxies) - alive,
		"round_robin": pr.roundRobin,
	}
}

// Refresh reloads proxies from the database.
func (pr *ProxyRotator) Refresh(db *sql.DB, groupID int64) error {
	newPR, err := NewProxyRotator(db, groupID)
	if err != nil {
		return err
	}
	pr.mu.Lock()
	defer pr.mu.Unlock()
	pr.proxies = newPR.proxies
	return nil
}

// NoProxyRotator returns nil proxy (direct connection).
func NoProxyRotator() func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) { return nil, nil }
}

// ParseProxyAddr extracts host:port from a proxy URL string.
func ParseProxyAddr(proxyURL string) string {
	if strings.Contains(proxyURL, "@") {
		// user:pass@host:port -> host:port
		parts := strings.SplitN(proxyURL, "@", 2)
		if len(parts) == 2 {
			return parts[1]
		}
	}
	u, err := url.Parse(proxyURL)
	if err == nil {
		return u.Host
	}
	return proxyURL
}

// CheckProxyAlive tests if a proxy is reachable.
func CheckProxyAlive(ctx context.Context, proxyURL string, testURL string, timeout time.Duration) (bool, int, error) {
	proxy, err := url.Parse(proxyURL)
	if err != nil {
		return false, 0, err
	}

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxy),
		},
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "GET", testURL, nil)
	if err != nil {
		return false, 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ProxyCheck/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return false, 0, err
	}
	defer resp.Body.Close()

	latency := int(time.Since(start).Milliseconds())
	return resp.StatusCode < 500, latency, nil
}
