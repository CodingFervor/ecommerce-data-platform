package crawler

import (
	"context"
	"math"
	"math/rand"
	"time"

	"github.com/CodingFervor/ecommerce-data-platform/pkg/logger"
)

// BehaviorSimulator simulates human-like browsing behavior to avoid bot detection.
type BehaviorSimulator struct {
	// Configuration
	Mode              string // "conservative", "normal", "aggressive"
	MinPageDwellTime  time.Duration
	MaxPageDwellTime  time.Duration
	MinRequestDelay   time.Duration
	MaxRequestDelay   time.Duration
	ReadSpeed         int // words per minute for "reading" simulation
	TypingSpeedMin    int // ms per character for search input simulation
	TypingSpeedMax    int

	// State
	sessionStart    time.Time
	requestHistory  []requestEvent
	currentProfile  *BrowserProfile
	sessionRequests int
	pagesVisited    int
	lastPageTime    time.Time
	dayNightFactor  float64 // adjusts behavior based on time of day
}

type requestEvent struct {
	URL       string
	Timestamp time.Time
	Duration  time.Duration
	Status    int
}

// BehaviorConfig holds configuration for behavior simulation.
type BehaviorConfig struct {
	Mode             string
	RequestsPerHour  int // target requests per hour
	JitterPercent    int // 0-100, how much to vary timing
	SimulateReading  bool
	SimulateTyping   bool
	SimulateScroll   bool
}

// NewBehaviorSimulator creates a behavior simulator with the given config.
func NewBehaviorSimulator(cfg BehaviorConfig) *BehaviorSimulator {
	bs := &BehaviorSimulator{
		Mode:           cfg.Mode,
		sessionStart:   time.Now(),
		requestHistory: make([]requestEvent, 0),
	}

	switch cfg.Mode {
	case "conservative":
		// Very slow, safe for high-security targets
		bs.MinPageDwellTime = 8 * time.Second
		bs.MaxPageDwellTime = 25 * time.Second
		bs.MinRequestDelay = 5 * time.Second
		bs.MaxRequestDelay = 15 * time.Second
		bs.ReadSpeed = 150 // slow reader
		bs.TypingSpeedMin = 80
		bs.TypingSpeedMax = 200
	case "aggressive":
		// Faster but still randomized
		bs.MinPageDwellTime = 1 * time.Second
		bs.MaxPageDwellTime = 5 * time.Second
		bs.MinRequestDelay = 500 * time.Millisecond
		bs.MaxRequestDelay = 2 * time.Second
		bs.ReadSpeed = 400
		bs.TypingSpeedMin = 30
		bs.TypingSpeedMax = 80
	default: // "normal"
		bs.MinPageDwellTime = 3 * time.Second
		bs.MaxPageDwellTime = 12 * time.Second
		bs.MinRequestDelay = 2 * time.Second
		bs.MaxRequestDelay = 6 * time.Second
		bs.ReadSpeed = 250
		bs.TypingSpeedMin = 50
		bs.TypingSpeedMax = 150
	}

	// Override from RequestsPerHour if set
	if cfg.RequestsPerHour > 0 {
		avgDelay := time.Hour / time.Duration(cfg.RequestsPerHour)
		jitter := float64(cfg.JitterPercent) / 100.0
		bs.MinRequestDelay = time.Duration(float64(avgDelay) * (1.0 - jitter))
		bs.MaxRequestDelay = time.Duration(float64(avgDelay) * (1.0 + jitter))
	}

	bs.updateDayNightFactor()
	return bs
}

// PreRequestDelay waits before making a request, simulating human think time.
func (bs *BehaviorSimulator) PreRequestDelay(ctx context.Context, url string) error {
	delay := bs.calculateDelay(url)

	logger.Debug("behavior delay", "delay_ms", delay.Milliseconds(), "url", url)

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

// PostPageDelay simulates time spent "reading" a page before the next action.
func (bs *BehaviorSimulator) PostPageDelay(ctx context.Context, contentLength int) error {
	// Estimate reading time based on content length
	readTime := bs.estimateReadingTime(contentLength)

	// Add some random variation (±30%)
	variation := time.Duration(float64(readTime) * (0.7 + rand.Float64()*0.6))
	if variation < bs.MinPageDwellTime {
		variation = bs.MinPageDwellTime + time.Duration(rand.Int63n(int64(bs.MaxPageDwellTime-bs.MinPageDwellTime)))
	}
	if variation > bs.MaxPageDwellTime*2 {
		variation = bs.MaxPageDwellTime
	}

	// Apply day/night factor (slower at night)
	variation = time.Duration(float64(variation) * bs.dayNightFactor)

	bs.pagesVisited++
	bs.lastPageTime = time.Now()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(variation):
		return nil
	}
}

// SimulateSearchTyping returns a delay that simulates typing a search keyword.
func (bs *BehaviorSimulator) SimulateSearchTyping(keyword string) time.Duration {
	charCount := len([]rune(keyword))
	totalMs := 0
	for i := 0; i < charCount; i++ {
		// Each character has random delay
		charDelay := bs.TypingSpeedMin + rand.Intn(bs.TypingSpeedMax-bs.TypingSpeedMin)
		// Occasional pause (thinking)
		if rand.Intn(8) == 0 {
			charDelay += 200 + rand.Intn(400)
		}
		// Occasional typo + correction
		if rand.Intn(20) == 0 {
			charDelay += 300 + rand.Intn(500)
		}
		totalMs += charDelay
	}
	return time.Duration(totalMs) * time.Millisecond
}

// SimulateScrollDelay returns incremental delays for scroll-based loading (infinite scroll).
func (bs *BehaviorSimulator) SimulateScrollDelay(scrollNumber int) time.Duration {
	// First few scrolls happen faster, then slow down (fatigue)
	base := 2.0 + float64(scrollNumber)*0.3
	if base > 8.0 {
		base = 8.0
	}
	// Add jitter
	delay := base + rand.Float64()*2.0
	return time.Duration(delay * float64(time.Second))
}

// RecordRequest records a request for pattern analysis.
func (bs *BehaviorSimulator) RecordRequest(url string, duration time.Duration, status int) {
	bs.sessionRequests++
	bs.requestHistory = append(bs.requestHistory, requestEvent{
		URL:       url,
		Timestamp: time.Now(),
		Duration:  duration,
		Status:    status,
	})

	// Trim history if too long
	if len(bs.requestHistory) > 1000 {
		bs.requestHistory = bs.requestHistory[500:]
	}
}

// ShouldTakeBreak returns true if the simulator thinks it's time for a longer pause.
func (bs *BehaviorSimulator) ShouldTakeBreak() bool {
	// After 20-40 requests, take a longer break
	threshold := 20 + rand.Intn(20)
	if bs.sessionRequests%threshold == 0 && bs.sessionRequests > 0 {
		return true
	}

	// Check for burst pattern (too many requests in short time)
	if len(bs.requestHistory) >= 10 {
		last10 := bs.requestHistory[len(bs.requestHistory)-10:]
		elapsed := time.Since(last10[0].Timestamp)
		if elapsed < 30*time.Second {
			return true // Too fast, slow down
		}
	}

	return false
}

// TakeBreak pauses for a simulated "break" (coffee, bathroom, etc.)
func (bs *BehaviorSimulator) TakeBreak(ctx context.Context) error {
	breakDuration := time.Duration(30+rand.Intn(120)) * time.Second // 30s - 2.5min
	logger.Info("taking behavior break", "duration", breakDuration)

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(breakDuration):
		return nil
	}
}

// ShouldRotateSession returns true if the current session should be rotated.
func (bs *BehaviorSimulator) ShouldRotateSession() bool {
	// Rotate after 50-100 requests or 30-60 minutes
	maxRequests := 50 + rand.Intn(50)
	if bs.sessionRequests >= maxRequests {
		return true
	}

	maxDuration := time.Duration(30+rand.Intn(30)) * time.Minute
	if time.Since(bs.sessionStart) > maxDuration {
		return true
	}

	return false
}

// ResetSession resets the session state (for session rotation).
func (bs *BehaviorSimulator) ResetSession() {
	bs.sessionStart = time.Now()
	bs.sessionRequests = 0
	bs.pagesVisited = 0
	bs.lastPageTime = time.Now()
	bs.requestHistory = bs.requestHistory[:0]
	bs.updateDayNightFactor()
}

// SetProfile associates a browser profile with this behavior session.
func (bs *BehaviorSimulator) SetProfile(profile *BrowserProfile) {
	bs.currentProfile = profile
}

// Stats returns behavior simulation statistics.
func (bs *BehaviorSimulator) Stats() map[string]interface{} {
	return map[string]interface{}{
		"mode":             bs.Mode,
		"session_requests": bs.sessionRequests,
		"pages_visited":    bs.pagesVisited,
		"session_duration": time.Since(bs.sessionStart).String(),
		"day_night_factor": bs.dayNightFactor,
	}
}

// internal helpers

func (bs *BehaviorSimulator) calculateDelay(url string) time.Duration {
	base := bs.MinRequestDelay + time.Duration(rand.Int63n(int64(bs.MaxRequestDelay-bs.MinRequestDelay)))

	// Apply Gaussian-like distribution (central tendency)
	// Use Box-Muller transform for more realistic timing
	u1 := rand.Float64()
	u2 := rand.Float64()
	if u1 == 0 {
		u1 = 0.0001
	}
	z := math.Sqrt(-2.0*math.Log(u1)) * math.Cos(2.0*math.Pi*u2)
	gaussianOffset := time.Duration(z * float64(base) * 0.2)
	base += gaussianOffset

	// Ensure non-negative
	if base < 0 {
		base = bs.MinRequestDelay
	}

	// Apply day/night factor
	base = time.Duration(float64(base) * bs.dayNightFactor)

	// Longer delay for search pages (user is "reading results")
	if len(bs.requestHistory) > 0 {
		last := bs.requestHistory[len(bs.requestHistory)-1]
		if bs.isSearchPage(last.URL) {
			extra := time.Duration(rand.Intn(3000)) * time.Millisecond
			base += extra
		}
	}

	return base
}

func (bs *BehaviorSimulator) estimateReadingTime(contentLength int) time.Duration {
	// Assume ~5 chars per word, 250 words per minute
	words := contentLength / 5
	readMinutes := float64(words) / float64(bs.ReadSpeed)
	// Cap at max dwell time
	maxMinutes := bs.MaxPageDwellTime.Minutes()
	if readMinutes > maxMinutes {
		readMinutes = maxMinutes
	}
	// People don't read everything, typically scan 30-70%
	readMinutes *= 0.3 + rand.Float64()*0.4
	return time.Duration(readMinutes * float64(time.Minute))
}

func (bs *BehaviorSimulator) updateDayNightFactor() {
	hour := time.Now().Hour()
	switch {
	case hour >= 0 && hour < 6:   // late night: slower browsing
		bs.dayNightFactor = 1.3 + rand.Float64()*0.3
	case hour >= 6 && hour < 9:   // early morning: normal
		bs.dayNightFactor = 1.0 + rand.Float64()*0.2
	case hour >= 9 && hour < 12:  // morning: fast
		bs.dayNightFactor = 0.9 + rand.Float64()*0.15
	case hour >= 12 && hour < 14: // lunch: slightly slower
		bs.dayNightFactor = 1.1 + rand.Float64()*0.2
	case hour >= 14 && hour < 18: // afternoon: normal
		bs.dayNightFactor = 1.0 + rand.Float64()*0.15
	case hour >= 18 && hour < 22: // evening: slower
		bs.dayNightFactor = 1.15 + rand.Float64()*0.2
	default:                       // night: slower
		bs.dayNightFactor = 1.25 + rand.Float64()*0.3
	}
}

func (bs *BehaviorSimulator) isSearchPage(url string) bool {
	// Simple heuristic for search/listing pages
	return containsAny(url, "search", "list", "catalog", "category", "keyword")
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if len(s) > 0 && len(sub) > 0 {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}
