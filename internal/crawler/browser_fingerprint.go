package crawler

import (
	"fmt"
	"math/rand"
	"strings"
)

// BrowserProfile represents a complete, consistent browser fingerprint.
// All fields must be internally consistent (e.g. UA must match Sec-Ch-Ua platform).
type BrowserProfile struct {
	// Identity
	Name           string // e.g. "chrome_win", "firefox_mac", "safari_ios"
	UserAgent      string
	Platform       string // "Windows", "macOS", "Linux", "Android", "iOS"
	PlatformVer    string // "15.0.0", "10_15_7"
	Browser        string // "chrome", "firefox", "safari", "edge"
	BrowserVersion string // "124.0.0.0"
	Engine         string // "blink", "gecko", "webkit"

	// Sec-Ch-Ua headers (Chrome-based only)
	SecChUa          string
	SecChUaMobile    string // "?0" or "?1"
	SecChUaPlatform  string
	SecChUaPlatformV string

	// Viewport
	ScreenWidth  int
	ScreenHeight int
	ColorDepth   int
	PixelRatio   float64

	// HTTP headers
	Accept          string
	AcceptLanguage  string
	AcceptEncoding  string
	SecFetchDest    string
	SecFetchMode    string
	SecFetchSite    string
	SecFetchUser    string
	UpgradeInsecure string
	CacheControl    string

	// Connection
	MaxConnections    int
	MaxConnectionsHost int

	// TLS cipher suites preference (ordered list of hex IDs)
	TLSCipherSuites []uint16
}

// BrowserProfilePool holds pre-built browser profiles.
type BrowserProfilePool struct {
	profiles []*BrowserProfile
}

// NewBrowserProfilePool creates a pool of realistic browser profiles.
func NewBrowserProfilePool() *BrowserProfilePool {
	return &BrowserProfilePool{
		profiles: buildAllProfiles(),
	}
}

// Random returns a random browser profile from the pool.
func (p *BrowserProfilePool) Random() *BrowserProfile {
	if len(p.profiles) == 0 {
		return defaultChromeProfile()
	}
	return p.profiles[rand.Intn(len(p.profiles))]
}

// GetByName returns a profile by name, or a random one if not found.
func (p *BrowserProfilePool) GetByName(name string) *BrowserProfile {
	for _, prof := range p.profiles {
		if prof.Name == name {
			return prof
		}
	}
	return p.Random()
}

// All returns all available profiles.
func (p *BrowserProfilePool) All() []*BrowserProfile {
	return p.profiles
}

// ApplyHeaders sets all browser-specific headers on an http.Request.
func (bp *BrowserProfile) ApplyHeaders(setHeader func(string, string)) {
	setHeader("User-Agent", bp.UserAgent)
	setHeader("Accept", bp.Accept)
	setHeader("Accept-Language", bp.AcceptLanguage)
	setHeader("Accept-Encoding", bp.AcceptEncoding)

	if bp.Browser == "chrome" || bp.Browser == "edge" {
		setHeader("Sec-Ch-Ua", bp.SecChUa)
		setHeader("Sec-Ch-Ua-Mobile", bp.SecChUaMobile)
		setHeader("Sec-Ch-Ua-Platform", bp.SecChUaPlatform)
		setHeader("Upgrade-Insecure-Requests", bp.UpgradeInsecure)
		setHeader("Sec-Fetch-Dest", bp.SecFetchDest)
		setHeader("Sec-Fetch-Mode", bp.SecFetchMode)
		setHeader("Sec-Fetch-Site", bp.SecFetchSite)
		setHeader("Sec-Fetch-User", bp.SecFetchUser)
		setHeader("Cache-Control", bp.CacheControl)
	}
}

// AcceptHeaders returns headers suitable for different resource types.
func (bp *BrowserProfile) AcceptHeaders(resourceType string) (accept string) {
	switch resourceType {
	case "json":
		return "application/json, text/javascript, */*; q=0.01"
	case "image":
		return "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8"
	case "css":
		return "text/css,*/*;q=0.1"
	case "js":
		return "*/*"
	case "font":
		return "font/woff2;font/woff;font/ttf;font/otf,application/font-woff2;q=0.9"
	default:
		return bp.Accept
	}
}

// SecFetchHeaders returns the appropriate Sec-Fetch-* headers for the request context.
func (bp *BrowserProfile) SecFetchHeaders(navigateType string) map[string]string {
	m := map[string]string{}

	switch navigateType {
	case "navigate":
		m["Sec-Fetch-Dest"] = "document"
		m["Sec-Fetch-Mode"] = "navigate"
		m["Sec-Fetch-Site"] = "none"
		m["Sec-Fetch-User"] = "?1"
	case "navigate-same-origin":
		m["Sec-Fetch-Dest"] = "document"
		m["Sec-Fetch-Mode"] = "navigate"
		m["Sec-Fetch-Site"] = "same-origin"
		m["Sec-Fetch-User"] = "?1"
	case "xhr":
		m["Sec-Fetch-Dest"] = "empty"
		m["Sec-Fetch-Mode"] = "cors"
		m["Sec-Fetch-Site"] = "same-origin"
	case "fetch":
		m["Sec-Fetch-Dest"] = "empty"
		m["Sec-Fetch-Mode"] = "cors"
		m["Sec-Fetch-Site"] = "cross-site"
	case "resource":
		m["Sec-Fetch-Dest"] = "script"
		m["Sec-Fetch-Mode"] = "no-cors"
		m["Sec-Fetch-Site"] = "cross-site"
	case "image":
		m["Sec-Fetch-Dest"] = "image"
		m["Sec-Fetch-Mode"] = "no-cors"
		m["Sec-Fetch-Site"] = "cross-site"
	}

	return m
}

// BuildRefererChain creates a realistic referer for a navigation.
func (bp *BrowserProfile) BuildReferer(targetURL, source string) string {
	if source != "" {
		return source
	}
	// For direct navigation (first page), no referer or origin-only
	if rand.Intn(3) == 0 {
		return "" // ~33% chance of no referer (direct visit)
	}
	return "https://www.google.com/search?q=product"
}

// buildAllProfiles creates the full set of browser profiles.
func buildAllProfiles() []*BrowserProfile {
	var profiles []*BrowserProfile

	// Chrome 125 on Windows 10/11
	profiles = append(profiles, &BrowserProfile{
		Name: "chrome_125_win11", Browser: "chrome", BrowserVersion: "125.0.0.0",
		Engine: "blink", Platform: "Windows", PlatformVer: "15.0.0",
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36",
		SecChUa:          `"Google Chrome";v="125", "Chromium";v="125", "Not.A/Brand";v="24"`,
		SecChUaMobile:    "?0",
		SecChUaPlatform:  `"Windows"`,
		SecChUaPlatformV: `"15.0.0"`,
		ScreenWidth: 1920, ScreenHeight: 1080, ColorDepth: 24, PixelRatio: 1.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
		AcceptLanguage:  randomAcceptLanguage("zh-CN"),
		AcceptEncoding:  "gzip, deflate, br, zstd",
		SecFetchDest: "document", SecFetchMode: "navigate", SecFetchSite: "none", SecFetchUser: "?1",
		UpgradeInsecure: "1", CacheControl: "max-age=0",
		MaxConnections: 100, MaxConnectionsHost: 20,
		TLSCipherSuites: chromeCipherSuites(),
	})

	// Chrome 124 on macOS
	profiles = append(profiles, &BrowserProfile{
		Name: "chrome_124_mac", Browser: "chrome", BrowserVersion: "124.0.0.0",
		Engine: "blink", Platform: "macOS", PlatformVer: "14.4.1",
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
		SecChUa:          `"Chromium";v="124", "Google Chrome";v="124", "Not-A.Brand";v="99"`,
		SecChUaMobile:    "?0",
		SecChUaPlatform:  `"macOS"`,
		SecChUaPlatformV: `"14.4.1"`,
		ScreenWidth: 2560, ScreenHeight: 1440, ColorDepth: 24, PixelRatio: 2.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
		AcceptLanguage:  randomAcceptLanguage("en-US"),
		AcceptEncoding:  "gzip, deflate, br",
		SecFetchDest: "document", SecFetchMode: "navigate", SecFetchSite: "none", SecFetchUser: "?1",
		UpgradeInsecure: "1", CacheControl: "max-age=0",
		MaxConnections: 100, MaxConnectionsHost: 20,
		TLSCipherSuites: chromeCipherSuites(),
	})

	// Chrome 125 on macOS (Apple Silicon)
	profiles = append(profiles, &BrowserProfile{
		Name: "chrome_125_mac_arm", Browser: "chrome", BrowserVersion: "125.0.0.0",
		Engine: "blink", Platform: "macOS", PlatformVer: "14.5",
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36",
		SecChUa:          `"Google Chrome";v="125", "Chromium";v="125", "Not.A/Brand";v="24"`,
		SecChUaMobile:    "?0",
		SecChUaPlatform:  `"macOS"`,
		SecChUaPlatformV: `"14.5.0"`,
		ScreenWidth: 3024, ScreenHeight: 1964, ColorDepth: 24, PixelRatio: 2.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("en-US"),
		AcceptEncoding:  "gzip, deflate, br, zstd",
		SecFetchDest: "document", SecFetchMode: "navigate", SecFetchSite: "none", SecFetchUser: "?1",
		UpgradeInsecure: "1", CacheControl: "no-cache",
		MaxConnections: 100, MaxConnectionsHost: 20,
		TLSCipherSuites: chromeCipherSuites(),
	})

	// Edge 125 on Windows
	profiles = append(profiles, &BrowserProfile{
		Name: "edge_125_win", Browser: "edge", BrowserVersion: "125.0.0.0",
		Engine: "blink", Platform: "Windows", PlatformVer: "15.0.0",
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36 Edg/125.0.0.0",
		SecChUa:          `"Microsoft Edge";v="125", "Chromium";v="125", "Not.A/Brand";v="24"`,
		SecChUaMobile:    "?0",
		SecChUaPlatform:  `"Windows"`,
		SecChUaPlatformV: `"15.0.0"`,
		ScreenWidth: 1920, ScreenHeight: 1080, ColorDepth: 24, PixelRatio: 1.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("zh-CN"),
		AcceptEncoding:  "gzip, deflate, br",
		SecFetchDest: "document", SecFetchMode: "navigate", SecFetchSite: "none", SecFetchUser: "?1",
		UpgradeInsecure: "1", CacheControl: "max-age=0",
		MaxConnections: 100, MaxConnectionsHost: 20,
		TLSCipherSuites: chromeCipherSuites(),
	})

	// Firefox 126 on Windows
	profiles = append(profiles, &BrowserProfile{
		Name: "firefox_126_win", Browser: "firefox", BrowserVersion: "126.0",
		Engine: "gecko", Platform: "Windows", PlatformVer: "10.0",
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:126.0) Gecko/20100101 Firefox/126.0",
		SecChUa: "", SecChUaMobile: "", SecChUaPlatform: "", SecChUaPlatformV: "",
		ScreenWidth: 1920, ScreenHeight: 1080, ColorDepth: 24, PixelRatio: 1.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("zh-CN"),
		AcceptEncoding:  "gzip, deflate, br",
		MaxConnections: 90, MaxConnectionsHost: 15,
		TLSCipherSuites: firefoxCipherSuites(),
	})

	// Firefox 126 on Linux
	profiles = append(profiles, &BrowserProfile{
		Name: "firefox_126_linux", Browser: "firefox", BrowserVersion: "126.0",
		Engine: "gecko", Platform: "Linux", PlatformVer: "x86_64",
		UserAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:126.0) Gecko/20100101 Firefox/126.0",
		SecChUa: "", SecChUaMobile: "", SecChUaPlatform: "", SecChUaPlatformV: "",
		ScreenWidth: 1920, ScreenHeight: 1080, ColorDepth: 24, PixelRatio: 1.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("en-US"),
		AcceptEncoding:  "gzip, deflate, br",
		MaxConnections: 90, MaxConnectionsHost: 15,
		TLSCipherSuites: firefoxCipherSuites(),
	})

	// Safari 17.4 on macOS
	profiles = append(profiles, &BrowserProfile{
		Name: "safari_17_mac", Browser: "safari", BrowserVersion: "17.4",
		Engine: "webkit", Platform: "macOS", PlatformVer: "14.4.1",
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
		SecChUa: "", SecChUaMobile: "", SecChUaPlatform: "", SecChUaPlatformV: "",
		ScreenWidth: 2560, ScreenHeight: 1440, ColorDepth: 24, PixelRatio: 2.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("en-US"),
		AcceptEncoding:  "gzip, deflate, br",
		MaxConnections: 60, MaxConnectionsHost: 10,
		TLSCipherSuites: safariCipherSuites(),
	})

	// Chrome 125 on Android
	profiles = append(profiles, &BrowserProfile{
		Name: "chrome_125_android", Browser: "chrome", BrowserVersion: "125.0.0.0",
		Engine: "blink", Platform: "Android", PlatformVer: "14",
		UserAgent: "Mozilla/5.0 (Linux; Android 14; Pixel 8 Pro) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.6422.113 Mobile Safari/537.36",
		SecChUa:          `"Google Chrome";v="125", "Chromium";v="125", "Not.A/Brand";v="24"`,
		SecChUaMobile:    "?1",
		SecChUaPlatform:  `"Android"`,
		SecChUaPlatformV: `"14.0.0"`,
		ScreenWidth: 1080, ScreenHeight: 2400, ColorDepth: 24, PixelRatio: 2.625,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("zh-CN"),
		AcceptEncoding:  "gzip, deflate, br",
		SecFetchDest: "document", SecFetchMode: "navigate", SecFetchSite: "none", SecFetchUser: "?1",
		UpgradeInsecure: "1", CacheControl: "max-age=0",
		MaxConnections: 60, MaxConnectionsHost: 10,
		TLSCipherSuites: chromeCipherSuites(),
	})

	// Safari on iOS
	profiles = append(profiles, &BrowserProfile{
		Name: "safari_17_ios", Browser: "safari", BrowserVersion: "17.4",
		Engine: "webkit", Platform: "iOS", PlatformVer: "17.4",
		UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1",
		SecChUa: "", SecChUaMobile: "", SecChUaPlatform: "", SecChUaPlatformV: "",
		ScreenWidth: 1179, ScreenHeight: 2556, ColorDepth: 24, PixelRatio: 3.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("zh-CN"),
		AcceptEncoding:  "gzip, deflate, br",
		MaxConnections: 60, MaxConnectionsHost: 10,
		TLSCipherSuites: safariCipherSuites(),
	})

	// Chrome 122 on Windows (older but common)
	profiles = append(profiles, &BrowserProfile{
		Name: "chrome_122_win", Browser: "chrome", BrowserVersion: "122.0.0.0",
		Engine: "blink", Platform: "Windows", PlatformVer: "15.0.0",
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36",
		SecChUa:          `"Chromium";v="122", "Not(A:Brand";v="24", "Google Chrome";v="122"`,
		SecChUaMobile:    "?0",
		SecChUaPlatform:  `"Windows"`,
		SecChUaPlatformV: `"15.0.0"`,
		ScreenWidth: 1366, ScreenHeight: 768, ColorDepth: 24, PixelRatio: 1.0,
		Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		AcceptLanguage:  randomAcceptLanguage("zh-CN"),
		AcceptEncoding:  "gzip, deflate, br",
		SecFetchDest: "document", SecFetchMode: "navigate", SecFetchSite: "none", SecFetchUser: "?1",
		UpgradeInsecure: "1", CacheControl: "max-age=0",
		MaxConnections: 100, MaxConnectionsHost: 20,
		TLSCipherSuites: chromeCipherSuites(),
	})

	return profiles
}

func defaultChromeProfile() *BrowserProfile {
	p := NewBrowserProfilePool()
	return p.profiles[0]
}

func randomAcceptLanguage(primary string) string {
	langs := map[string][]string{
		"zh-CN": {
			"zh-CN,zh;q=0.9,en;q=0.8",
			"zh-CN,zh;q=0.9",
			"zh-CN,zh;q=0.9,en-US;q=0.8,en;q=0.7",
			"zh-TW,zh;q=0.9,en-US;q=0.8,en;q=0.7",
		},
		"en-US": {
			"en-US,en;q=0.9",
			"en-US,en;q=0.9,zh-CN;q=0.8,zh;q=0.7",
			"en,en-US;q=0.9,zh-CN;q=0.8,zh;q=0.7",
			"en-GB,en;q=0.9,en-US;q=0.8",
		},
	}
	options, ok := langs[primary]
	if !ok {
		options = langs["en-US"]
	}
	return options[rand.Intn(len(options))]
}

// cipher suite sets for different browsers (to mimic TLS fingerprint / JA3)
func chromeCipherSuites() []uint16 {
	return []uint16{
		0x1301, 0x1302, 0x1303, // TLS_AES_128_GCM, TLS_AES_256_GCM, TLS_CHACHA20_POLY1305
		0xC02B, 0xC02F,         // TLS_ECDHE_ECDSA_WITH_AES_128_GCM, TLS_ECDHE_RSA_WITH_AES_128_GCM
		0xC02C, 0xC030,         // TLS_ECDHE_ECDSA_WITH_AES_256_GCM, TLS_ECDHE_RSA_WITH_AES_256_GCM
		0xCCA9, 0xCCA8,         // TLS_ECDHE_ECDSA_WITH_CHACHA20, TLS_ECDHE_RSA_WITH_CHACHA20
		0xC013, 0xC009,         // TLS_ECDHE_RSA_WITH_AES_128_CBC, TLS_ECDHE_ECDSA_WITH_AES_128_CBC
		0xC014, 0xC00A,         // TLS_ECDHE_RSA_WITH_AES_256_CBC, TLS_ECDHE_ECDSA_WITH_AES_256_CBC
		0x009C, 0x009D,         // TLS_RSA_WITH_AES_128_GCM, TLS_RSA_WITH_AES_256_GCM
		0x002F, 0x0035,         // TLS_RSA_WITH_AES_128_CBC, TLS_RSA_WITH_AES_256_CBC
		0x00FF,                 // renegotiation_info
	}
}

func firefoxCipherSuites() []uint16 {
	return []uint16{
		0x1301, 0x1302, 0x1303,
		0xC02B, 0xC02F,
		0xCCA9, 0xCCA8,
		0xC02C, 0xC030,
		0xC009, 0xC013,
		0xC00A, 0xC014,
		0x009C, 0x009D,
		0x002F, 0x0035,
		0x00FF,
	}
}

func safariCipherSuites() []uint16 {
	return []uint16{
		0x1301, 0x1302, 0x1303,
		0xC02B, 0xC02F,
		0xC02C, 0xC030,
		0xCCA9, 0xCCA8,
		0xC009, 0xC013,
		0xC00A, 0xC014,
		0x009C, 0x009D,
		0x002F, 0x0035,
		0x00FF,
	}
}

// RandomizeAcceptLanguage slightly varies the accept-language header to reduce fingerprint.
func RandomizeAcceptLanguage(base string) string {
	if rand.Intn(4) == 0 {
		// 25% chance to add a minor variation
		q := fmt.Sprintf("0.%d", rand.Intn(5)+5)
		return base + ",ja;q=" + q
	}
	return base
}

// RandomizeViewport returns a slightly varied viewport size around the base.
func RandomizeViewport(w, h int) (int, int) {
	// browsers report viewport as window size, slightly less than screen
	dw := rand.Intn(40) - 20  // +/- 20px
	dh := rand.Intn(80) - 40  // +/- 40px (toolbar etc)
	return w + dw, h + dh
}

// GenerateWebGLHash generates a pseudo WebGL renderer hash for the profile.
func GenerateWebGLHash(profile *BrowserProfile) string {
	seed := profile.Name + profile.Platform + fmt.Sprintf("%d", profile.ScreenWidth)
	return fmt.Sprintf("0x%08x", hashStringSimple(seed))
}

func hashStringSimple(s string) uint32 {
	var h uint32
	for _, c := range s {
		h = h*31 + uint32(c)
	}
	return h
}

// GenerateCanvasFingerprint returns a deterministic but unique canvas fingerprint per profile.
func GenerateCanvasFingerprint(profile *BrowserProfile) string {
	data := fmt.Sprintf("%s-%s-%d-%d-%d",
		profile.Name, profile.Platform,
		profile.ScreenWidth, profile.ScreenHeight, profile.ColorDepth)
	h := hashStringSimple(data)
	return fmt.Sprintf("%08x", h)
}

// PlatformDetectUA returns the likely platform from a User-Agent string.
func PlatformDetectUA(ua string) string {
	uaLow := strings.ToLower(ua)
	switch {
	case strings.Contains(uaLow, "android"):
		return "Android"
	case strings.Contains(uaLow, "iphone") || strings.Contains(uaLow, "ipad"):
		return "iOS"
	case strings.Contains(uaLow, "macintosh") || strings.Contains(uaLow, "mac os"):
		return "macOS"
	case strings.Contains(uaLow, "linux"):
		return "Linux"
	case strings.Contains(uaLow, "windows"):
		return "Windows"
	default:
		return "Unknown"
	}
}
