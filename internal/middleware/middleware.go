// Package middleware provides HTTP middleware for the MarkGo blog engine.
// It includes security, logging, CORS, rate limiting, and request tracking middleware.
package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/1mb-dev/markgo/internal/config"
	apperrors "github.com/1mb-dev/markgo/internal/errors"
)

// foucScriptHash is the SHA-256 (base64) of the inline FOUC-prevention script in
// web/templates/base.html. Required by the CSP script-src directive because the
// script reads localStorage before stylesheets load — it cannot move to an
// external file without reintroducing the flash. The hash is locked by
// TestSecurity_FOUCScriptHashMatches; editing the inline script without
// updating this constant fails the test before reaching users' browsers.
const foucScriptHash = "sha256-a5WrXwKmbsymAk3URteorxaIUb1TkQMRH7x8FSsnOt8="

// cspPolicy is the Content-Security-Policy emitted by Security(). Keep
// directives alphabetically ordered to make diffs reviewable.
//
// connect-src 'self' covers same-origin fetches: search, compose, AMA submit,
// offline-queue replay on reconnect, contact form, login. Adding analytics or
// a third-party error reporter requires extending this directive.
//
// img-src includes https: because article banner fields accept absolute URLs
// to externally-hosted images (operator's choice, see compose banner-path
// forms). data: covers favicons and inline preview thumbnails.
var cspPolicy = strings.Join([]string{
	"default-src 'self'",
	"base-uri 'self'",
	"connect-src 'self'",
	"font-src 'self'",
	"form-action 'self'",
	"frame-ancestors 'none'",
	"img-src 'self' data: https:",
	"object-src 'none'",
	"script-src 'self' '" + foucScriptHash + "'",
	"style-src 'self'",
}, "; ")

// permissionsPolicy denies access to powerful features the app does not use,
// including FLoC opt-out (interest-cohort).
const permissionsPolicy = "camera=(), microphone=(), geolocation=(), payment=(), usb=(), magnetometer=(), gyroscope=(), accelerometer=(), interest-cohort=()"

// hstsValue ships without preload — preload-list registration is irreversible
// without months of pain. Opt-in via v3.17+ after one cycle of observed stability.
const hstsValue = "max-age=31536000; includeSubDomains"

// Security adds security headers: X-Content-Type-Options, X-Frame-Options,
// Referrer-Policy, Strict-Transport-Security, Content-Security-Policy,
// Permissions-Policy. CSP can be disabled via the CSP_DISABLE env var for
// operators whose edge proxy emits its own policy.
func Security(cfg *config.Config) gin.HandlerFunc {
	cspEnabled := cfg == nil || !cfg.Security.CSPDisable
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Strict-Transport-Security", hstsValue)
		c.Header("Permissions-Policy", permissionsPolicy)
		if cspEnabled {
			c.Header("Content-Security-Policy", cspPolicy)
		}
		c.Next()
	}
}

// Performance logs request timing and basic metrics
func Performance(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		duration := time.Since(start)

		// Log slow requests (over 1 second)
		if duration > time.Second {
			logger.Warn("Slow request",
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"duration", duration,
				"status", c.Writer.Status(),
			)
		}

		// Add timing header
		c.Header("X-Response-Time", duration.String())
	}
}

// CORS lets the configured origins read responses: it sets
// Access-Control-Allow-Origin for an exact match and grants no preflight, so
// only simple cross-origin requests are readable, credential-less GETs in
// practice. OPTIONS is not special-cased: it routes and rate-limits like any
// request, and fails as a preflight.
func CORS(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[origin] = true
	}

	return func(c *gin.Context) {
		h := c.Writer.Header()
		// On every response, allowed origin or not. Add, never Set: downstream
		// handlers add their own Vary values to the same header.
		h.Add("Vary", "Origin")
		if origin := c.Request.Header.Get("Origin"); origin != "" && allowed[origin] {
			h.Set("Access-Control-Allow-Origin", origin)
		}
		c.Next()
	}
}

// rateLimiterRegistry tracks stop channels for all rate-limiter cleanup
// goroutines so they can be terminated together at graceful-shutdown time.
var (
	rateLimiterRegistry   []chan struct{}
	rateLimiterRegistryMu sync.Mutex
	rateLimiterRegistryWG sync.WaitGroup
)

// runRateLimitCleanup periodically prunes expired entries from a rate
// limiter's client map. Exits when stop is closed.
func runRateLimitCleanup(stop <-chan struct{}, mu *sync.RWMutex, clients map[string][]time.Time, window time.Duration) {
	defer rateLimiterRegistryWG.Done()
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			pruneRateLimitClients(mu, clients, window)
		}
	}
}

// pruneRateLimitClients drops timestamps older than window and removes
// clients whose history is fully expired.
func pruneRateLimitClients(mu *sync.RWMutex, clients map[string][]time.Time, window time.Duration) {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	for ip, times := range clients {
		var validTimes []time.Time
		for _, t := range times {
			if now.Sub(t) <= window {
				validTimes = append(validTimes, t)
			}
		}
		if len(validTimes) == 0 {
			delete(clients, ip)
		} else {
			clients[ip] = validTimes
		}
	}
}

// ShutdownRateLimiters stops the cleanup goroutines for every RateLimit
// instance created during the process lifetime and waits for them to exit.
// Safe to call multiple times.
func ShutdownRateLimiters() {
	rateLimiterRegistryMu.Lock()
	stops := rateLimiterRegistry
	rateLimiterRegistry = nil
	rateLimiterRegistryMu.Unlock()
	for _, stop := range stops {
		select {
		case <-stop:
		default:
			close(stop)
		}
	}
	rateLimiterRegistryWG.Wait()
}

// defaultLoopbackProxies is the trusted-proxy set applied when the operator
// leaves TRUSTED_PROXIES unset. A loopback peer is unspoofable from the network
// (a remote client cannot make its TCP peer address 127.0.0.1/::1), so trusting
// it lets ClientIP() honor the forwarded client behind a same-host reverse proxy
// — the dominant single-binary topology — while a forged X-Forwarded-For from a
// public peer is still ignored. 127.0.0.0/8 also covers IPv4-mapped ::ffff:127.*
// (gin's IPNet.Contains calls To4()); ::1/128 covers pure IPv6 loopback.
var defaultLoopbackProxies = []string{"127.0.0.0/8", "::1/128"}

// EffectiveTrustedProxies returns the proxies gin should trust: the operator's
// configured CIDRs when set, otherwise the loopback defaults. The operator's
// explicit list wins verbatim (an off-host proxy operator opts into precise
// control, and must list every hop incl. a same-host one — see .env.example);
// only the unset case auto-trusts loopback. Returns a fresh slice so callers
// can't mutate the shared default.
func EffectiveTrustedProxies(operator []string) []string {
	if len(operator) > 0 {
		return operator
	}
	return append([]string(nil), defaultLoopbackProxies...)
}

// RateLimit provides sliding window rate limiting with bounded memory
func RateLimit(requests int, window time.Duration) gin.HandlerFunc {
	const maxClients = 10000 // Prevent memory exhaustion attacks

	clients := make(map[string][]time.Time)
	var mu sync.RWMutex
	ceilingWarned := false // log the maxClients ceiling once (guarded by mu)

	stop := make(chan struct{})
	rateLimiterRegistryMu.Lock()
	rateLimiterRegistry = append(rateLimiterRegistry, stop)
	rateLimiterRegistryMu.Unlock()

	// Background cleanup goroutine to prevent unbounded growth. Exits on
	// ShutdownRateLimiters() so rolling restarts don't leak goroutines.
	rateLimiterRegistryWG.Add(1)
	go runRateLimitCleanup(stop, &mu, clients, window)

	return func(c *gin.Context) {
		// Skip rate limiting for static assets — a single page load
		// requests 20+ static files; counting them exhausts the budget.
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/static/") || path == "/favicon.ico" || path == "/sw.js" {
			c.Next()
			return
		}

		// Key on ClientIP(): the server calls SetTrustedProxies at startup with
		// the parsed TRUSTED_PROXIES, or the loopback defaults when unset (see
		// EffectiveTrustedProxies), so gin honors X-Forwarded-For only from
		// trusted peers — otherwise ClientIP() returns the direct peer
		// (RemoteAddr, port stripped). Either way the key is the real client,
		// not a spoofable header.
		ip := c.ClientIP()
		if ip == "" {
			// ClientIP() returns "" when RemoteAddr isn't a parseable host:port
			// (e.g. a unix-socket transport). Fall back to the raw RemoteAddr so
			// distinct connections don't collapse into one shared bucket.
			ip = c.Request.RemoteAddr
		}

		now := time.Now()

		mu.Lock()
		defer mu.Unlock()

		// Prevent memory exhaustion: reject if too many unique IPs
		if len(clients) >= maxClients && clients[ip] == nil {
			if !ceilingWarned {
				ceilingWarned = true
				// Otherwise this collapse is silent: every new IP gets a 429 with
				// no signal as to why. Warn once so the operator can diagnose it.
				slog.Warn("rate limiter client ceiling reached — rejecting new client IPs (distributed traffic or a flood)",
					"max_clients", maxClients, "window", window.String())
			}
			c.Header("Retry-After", "3600")
			abortWithError(c, http.StatusTooManyRequests, "Too many requests — please wait")
			return
		}

		// Clean old entries for this IP
		if times, exists := clients[ip]; exists {
			var validTimes []time.Time
			for _, t := range times {
				if now.Sub(t) <= window {
					validTimes = append(validTimes, t)
				}
			}
			clients[ip] = validTimes
		}

		// Check rate limit
		if len(clients[ip]) >= requests {
			retryAfter := int(window.Seconds())
			c.Header("Retry-After", fmt.Sprintf("%d", retryAfter))
			abortWithError(c, http.StatusTooManyRequests, "Too many requests — please wait")
			return
		}

		// Add current request
		if clients[ip] == nil {
			clients[ip] = make([]time.Time, 0, requests)
		}
		clients[ip] = append(clients[ip], now)
		c.Next()
	}
}

// ProxyTrustWarning warns once when markgo appears to be running behind a reverse
// proxy with TRUSTED_PROXIES unset. It alarms on the observed failure itself:
// when many distinct forwarded client IPs collapse onto a single ClientIP, a real
// proxy is forwarding real clients while gin (trusting nothing) keys the rate
// limiter on the proxy's own IP — throttling every visitor as one. Detecting the
// collapse, rather than guessing from the peer-IP class, catches proxies on
// public and private addresses alike, and a lone spoofed header can't trip it
// (it would need to forge many distinct forwarded clients). Mount only when
// TRUSTED_PROXIES is empty; fires at most once.
func ProxyTrustWarning(logger *slog.Logger) gin.HandlerFunc {
	const (
		collapseThreshold = 3   // distinct forwarded clients on one ClientIP ⇒ an ignored proxy
		maxTrackedKeys    = 128 // bound memory; the warning only needs to fire once
	)
	var (
		warned   atomic.Bool
		mu       sync.Mutex
		observed = make(map[string]map[string]struct{}) // ClientIP → set of forwarded client IPs
	)
	return func(c *gin.Context) {
		if warned.Load() {
			c.Next()
			return
		}
		fwd := forwardedClientIP(c)
		key := c.ClientIP()
		// No forwarded header, or gin already resolved to the forwarded client
		// (a trusted proxy) — nothing to detect.
		if fwd == "" || fwd == key {
			c.Next()
			return
		}

		// All access to observed and its inner sets is under mu; warned latches
		// the one-shot warning. observed is never nil'd — the warned.Load() gate
		// stops further growth, and the map is bounded to maxTrackedKeys, so
		// there's no nil-map write race. The collapse count is snapshotted under
		// the lock (n) and logged after unlock — never re-read from the shared
		// set, which a concurrent request could be writing.
		mu.Lock()
		set := observed[key]
		if set == nil {
			if len(observed) >= maxTrackedKeys {
				mu.Unlock()
				c.Next()
				return
			}
			set = make(map[string]struct{})
			observed[key] = set
		}
		set[fwd] = struct{}{}
		n := len(set)
		collapsed := n >= collapseThreshold
		mu.Unlock()

		if collapsed && warned.CompareAndSwap(false, true) {
			logger.Warn("rate limiter keying on a proxy IP — set TRUSTED_PROXIES to the proxy CIDR(s)",
				"client_ip", key, "distinct_forwarded_clients", n)
		}
		c.Next()
	}
}

// forwardedClientIP returns the leftmost (claimed original-client) address from
// X-Forwarded-For, falling back to X-Real-IP; "" if neither is present.
func forwardedClientIP(c *gin.Context) string {
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	return strings.TrimSpace(c.GetHeader("X-Real-IP"))
}

// generateRequestID generates a simple request ID
func generateRequestID() string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		slog.Warn("Request ID generation failed, using timestamp fallback", "error", err)
		return fmt.Sprintf("req_%d", time.Now().UnixNano())
	}
	return base64.URLEncoding.EncodeToString(bytes)
}

// Logger provides basic request logging.
// Static asset requests are demoted to debug level to reduce log noise.
func Logger(logger *slog.Logger) gin.HandlerFunc {
	return gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		if strings.HasPrefix(param.Path, "/static/") || param.Path == "/favicon.ico" {
			logger.Debug("Request",
				"method", param.Method,
				"path", param.Path,
				"status", param.StatusCode,
				"duration", param.Latency,
			)
			return ""
		}
		logger.Info("Request",
			"method", param.Method,
			"path", param.Path,
			"status", param.StatusCode,
			"duration", param.Latency,
		)
		return ""
	})
}

// DefaultNoCache makes every response revalidate unless its route opts in with
// PublicMaxAge. Shared caches keep public responses whole, Set-Cookie and error
// statuses included, and replay them to every visitor. A Set-Cookie adds
// private, whatever set the value: renderHTML overwrites it after this runs.
func DefaultNoCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		w := &settleWriter{ResponseWriter: c.Writer, rule: privateOnCookie}
		c.Writer = w
		c.Next()
		w.settle() // bodyless responses are written by gin after the chain returns
	}
}

// PublicMaxAge lets shared caches keep a response for maxAge seconds. An error
// status reverts it to no-cache, so a 404 does not outlive the missing file. A
// Set-Cookie reverts it to private: no-cache alone lets a shared cache store the
// cookie and replay it to every visitor after a 304.
func PublicMaxAge(maxAge int) gin.HandlerFunc {
	value := "public, max-age=" + strconv.Itoa(maxAge)
	return func(c *gin.Context) {
		c.Header("Cache-Control", value)
		w := &settleWriter{ResponseWriter: c.Writer, rule: publicUnlessCookieOrError}
		c.Writer = w
		c.Next()
		w.settle()
	}
}

func privateOnCookie(w gin.ResponseWriter) {
	if len(w.Header().Values("Set-Cookie")) == 0 {
		return
	}
	cc := w.Header().Get("Cache-Control")
	if !strings.Contains(cc, "private") && !strings.Contains(cc, "no-store") {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
}

func publicUnlessCookieOrError(w gin.ResponseWriter) {
	switch {
	case len(w.Header().Values("Set-Cookie")) > 0:
		w.Header().Set("Cache-Control", "private, no-cache")
	case w.Status() >= http.StatusBadRequest:
		w.Header().Set("Cache-Control", "no-cache")
	}
}

// settleWriter applies its rule at the first byte, not at WriteHeader: gin's
// static handler records a 404 up front that the file server then replaces
// with 200, and a handler may set Cache-Control after the middleware ran.
type settleWriter struct {
	gin.ResponseWriter
	rule func(gin.ResponseWriter)
}

func (w *settleWriter) settle() {
	if !w.Written() {
		w.rule(w.ResponseWriter)
	}
}

func (w *settleWriter) WriteHeaderNow() {
	w.settle()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *settleWriter) Write(b []byte) (int, error) {
	w.settle()
	return w.ResponseWriter.Write(b)
}

func (w *settleWriter) WriteString(s string) (int, error) {
	w.settle()
	return w.ResponseWriter.WriteString(s)
}

// RequestTracker adds request tracking
func RequestTracker() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := generateRequestID()
		c.Header("X-Request-ID", requestID)
		c.Set("request_id", requestID)
		c.Next()
	}
}

// NoCache adds no-cache headers
func NoCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.Header("Pragma", "no-cache")
		c.Header("Expires", "0")
		c.Next()
	}
}

// RecoveryWithErrorHandler provides recovery with error handling for all panic types
func RecoveryWithErrorHandler(logger *slog.Logger) gin.HandlerFunc {
	return gin.RecoveryWithWriter(gin.DefaultWriter, func(c *gin.Context, recovered any) {
		switch v := recovered.(type) {
		case string:
			logger.Error("Panic recovered", "error", v)
		case error:
			logger.Error("Panic recovered", "error", v.Error())
		default:
			logger.Error("Panic recovered", "error", fmt.Sprintf("%v", v))
		}
		if !c.Writer.Written() {
			c.Data(http.StatusInternalServerError, "text/html; charset=utf-8",
				[]byte(apperrors.FallbackErrorHTML))
		}
		c.Abort()
	})
}

// ErrorHandler provides centralized error handling
func ErrorHandler(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if len(c.Errors) > 0 {
			logger.Error("Request error", "errors", c.Errors.String())
		}
	}
}

const (
	csrfCookieName = "_csrf"
	csrfFormField  = "_csrf"
	csrfHeaderName = "X-CSRF-Token"
	csrfTokenBytes = 32
)

// CSRF implements double-submit cookie CSRF protection.
// On GET/HEAD: reuses the existing _csrf cookie when present and well-formed (64-char hex);
// otherwise generates a new token and sets it as an HttpOnly cookie. Stored in gin context as "csrf_token".
// On other methods (POST, PUT, DELETE): verifies the form field or X-CSRF-Token header matches the cookie value.
// The cookie is session-stable across reads — SPA navigations that only swap <main>
// must not invalidate the meta-rendered token in <head>. Rotation happens only when
// the cookie is absent or malformed.
// secureCookie controls the Secure flag — set false for localhost/HTTP development.
func CSRF(secureCookie bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("csrf_secure", secureCookie)

		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			// Skip if SoftSessionAuth already set a valid CSRF token
			if token, exists := c.Get("csrf_token"); exists {
				if s, ok := token.(string); ok && s != "" {
					c.Next()
					return
				}
			}
			// Reuse a well-formed existing cookie so SPA navigations don't rotate
			// the token underneath stale meta tags rendered in a prior <head>.
			if existing, err := c.Cookie(csrfCookieName); err == nil && isValidCSRFToken(existing) {
				c.Set("csrf_token", existing)
				c.Next()
				return
			}
			token := generateCSRFToken()
			if token == "" {
				abortWithError(c, http.StatusInternalServerError, "Internal server error")
				return
			}
			c.SetSameSite(http.SameSiteStrictMode)
			c.SetCookie(csrfCookieName, token, 3600, "", "", secureCookie, true)
			c.Set("csrf_token", token)
			c.Next()
			return
		}

		cookieToken, err := c.Cookie(csrfCookieName)
		if err != nil || cookieToken == "" {
			abortWithError(c, http.StatusForbidden, "Session expired — please reload")
			return
		}

		// Check form field first (HTML forms), then header (JSON API requests)
		submittedToken := c.PostForm(csrfFormField)
		if submittedToken == "" {
			submittedToken = c.GetHeader(csrfHeaderName)
		}
		if submittedToken == "" || subtle.ConstantTimeCompare([]byte(submittedToken), []byte(cookieToken)) != 1 {
			abortWithError(c, http.StatusForbidden, "Request validation failed — please retry")
			return
		}

		c.Next()
	}
}

func generateCSRFToken() string {
	b := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(b); err != nil {
		slog.Error("CSRF token generation failed", "error", err)
		return ""
	}
	return hex.EncodeToString(b)
}
