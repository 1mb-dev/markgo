package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionStore_CreateAndValidate(t *testing.T) {
	store := NewSessionStore()

	token, err := store.Create("admin")
	require.NoError(t, err)
	assert.Len(t, token, 64) // 32 bytes = 64 hex chars

	username, valid := store.Validate(token)
	assert.True(t, valid)
	assert.Equal(t, "admin", username)
}

func TestSessionStore_ValidateEmpty(t *testing.T) {
	store := NewSessionStore()

	_, valid := store.Validate("")
	assert.False(t, valid)
}

func TestSessionStore_ValidateUnknownToken(t *testing.T) {
	store := NewSessionStore()

	_, valid := store.Validate("nonexistent")
	assert.False(t, valid)
}

func TestSessionStore_Delete(t *testing.T) {
	store := NewSessionStore()

	token, err := store.Create("admin")
	require.NoError(t, err)

	store.Delete(token)

	_, valid := store.Validate(token)
	assert.False(t, valid)
}

func TestSessionStore_Expired(t *testing.T) {
	store := NewSessionStore()

	// Manually store an expired session
	store.sessions.Store("expired-token", &session{
		username:  "admin",
		expiresAt: time.Now().Add(-1 * time.Hour),
	})

	_, valid := store.Validate("expired-token")
	assert.False(t, valid)

	// Confirm it was cleaned up
	_, exists := store.sessions.Load("expired-token")
	assert.False(t, exists)
}

func TestSessionAuth_ValidSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()
	token, _ := store.Create("admin")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: token})

	handler := SessionAuth(store)
	handler(c)

	assert.False(t, c.IsAborted())
	user, exists := c.Get("admin_user")
	assert.True(t, exists)
	assert.Equal(t, "admin", user)
}

func TestSessionAuth_NoSession_GET(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin", http.NoBody)

	handler := SessionAuth(store)
	handler(c)

	assert.True(t, c.IsAborted())
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSessionAuth_NoSession_POST(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/admin/cache/clear", http.NoBody)

	handler := SessionAuth(store)
	handler(c)

	assert.True(t, c.IsAborted())
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSessionAuth_InvalidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/compose", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: "bogus"})

	handler := SessionAuth(store)
	handler(c)

	assert.True(t, c.IsAborted())
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Empty(t, w.Header().Values("Set-Cookie"), "SessionAuth sets no cookie")
}

// --- SessionAware tests ---

func TestSessionAware_ValidSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()
	token, _ := store.Create("admin")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: token})

	handler := SessionAware(store)
	handler(c)

	assert.False(t, c.IsAborted())
	user, exists := c.Get("admin_user")
	assert.True(t, exists)
	assert.Equal(t, "admin", user)
	authenticated, exists := c.Get("authenticated")
	assert.True(t, exists)
	assert.Equal(t, true, authenticated)

	// Should NOT generate CSRF token for authenticated users
	_, hasCSRF := c.Get("csrf_token")
	assert.False(t, hasCSRF)
}

func TestSessionAware_NoSession_GET(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", http.NoBody)

	handler := SessionAware(store)
	handler(c)

	assert.False(t, c.IsAborted())

	// Should NOT set authenticated
	_, exists := c.Get("authenticated")
	assert.False(t, exists)

	// Read-only: no token in context, no cookie on a possibly cacheable response
	_, exists = c.Get("csrf_token")
	assert.False(t, exists)
	assert.Empty(t, w.Header().Values("Set-Cookie"))
}

func TestSessionAware_ReusesExistingCSRF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	// Valid 64-char hex token (32 bytes encoded) — test fixture; built
	// programmatically so it doesn't trip secret-scanners as a literal.
	validToken := strings.Repeat("abcdef0123456789", 4)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/writing", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_csrf", Value: validToken})

	handler := SessionAware(store)
	handler(c)

	assert.False(t, c.IsAborted())

	// Should reuse existing cookie value, not generate a new one
	csrfToken, exists := c.Get("csrf_token")
	assert.True(t, exists)
	assert.Equal(t, validToken, csrfToken)
	assert.Empty(t, w.Header().Values("Set-Cookie"))
}

func TestSessionAware_RejectsInvalidCSRFCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/writing", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_csrf", Value: "malformed-not-hex"})

	handler := SessionAware(store)
	handler(c)

	assert.False(t, c.IsAborted())

	// Ignores the malformed cookie and mints nothing
	_, exists := c.Get("csrf_token")
	assert.False(t, exists)
	assert.Empty(t, w.Header().Values("Set-Cookie"))
}

func TestSessionAware_NoSession_POST(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/contact", http.NoBody)

	handler := SessionAware(store)
	handler(c)

	// Should NOT abort — passes through
	assert.False(t, c.IsAborted())

	// Should NOT generate CSRF token on POST
	_, exists := c.Get("csrf_token")
	assert.False(t, exists)
}

// --- EnsureCSRFCookie tests ---

func csrfSetCookies(w *httptest.ResponseRecorder) []string {
	var out []string
	for _, sc := range w.Header().Values("Set-Cookie") {
		if strings.HasPrefix(sc, "_csrf=") {
			out = append(out, sc)
		}
	}
	return out
}

func TestEnsureCSRFCookie_MintsWithoutCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", http.NoBody)

	EnsureCSRFCookie(c, true)

	token, _ := c.Get("csrf_token")
	assert.Len(t, token, 64)
	set := csrfSetCookies(w)
	assert.Len(t, set, 1)
	assert.True(t, strings.HasPrefix(set[0], "_csrf="+token.(string)+";"))
	assert.Contains(t, set[0], "Secure")
	assert.Contains(t, set[0], "SameSite=Strict")
}

func TestEnsureCSRFCookie_RefreshesValidCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	existing := strings.Repeat("0123456789abcdef", 4)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_csrf", Value: existing})

	EnsureCSRFCookie(c, false)

	token, _ := c.Get("csrf_token")
	assert.Equal(t, existing, token)
	set := csrfSetCookies(w)
	assert.Len(t, set, 1)
	assert.True(t, strings.HasPrefix(set[0], "_csrf="+existing+";"))
}

func TestEnsureCSRFCookie_ReplacesMalformedCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_csrf", Value: "malformed-not-hex"})

	EnsureCSRFCookie(c, false)

	token, _ := c.Get("csrf_token")
	assert.Len(t, token, 64)
	assert.NotEqual(t, "malformed-not-hex", token)
}

func TestEnsureCSRFCookie_DoesNotDuplicateASetCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/compose", http.NoBody)
	GenerateCSRFToken(c, false) // what SoftSessionAuth/CSRF do earlier in the chain
	minted, _ := c.Get("csrf_token")

	EnsureCSRFCookie(c, false)

	token, _ := c.Get("csrf_token")
	assert.Equal(t, minted, token)
	assert.Len(t, csrfSetCookies(w), 1)
}

// --- SoftSessionAuth tests ---

func TestSoftSessionAuth_ValidSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()
	token, _ := store.Create("admin")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/compose", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: token})

	handler := SoftSessionAuth(store, false)
	handler(c)

	assert.False(t, c.IsAborted())
	user, exists := c.Get("admin_user")
	assert.True(t, exists)
	assert.Equal(t, "admin", user)
	authenticated, exists := c.Get("authenticated")
	assert.True(t, exists)
	assert.Equal(t, true, authenticated)
	_, authRequired := c.Get("auth_required")
	assert.False(t, authRequired)
}

func TestSoftSessionAuth_NoSession_GET(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/compose", http.NoBody)
	// A browser is the only caller that can render the overlay, and a browser always
	// sends this. Without it the request is non-committal and must be refused.
	c.Request.Header.Set("Accept", "text/html,application/xhtml+xml")

	handler := SoftSessionAuth(store, false)
	handler(c)

	// Should NOT abort — allows handler to run
	assert.False(t, c.IsAborted())

	// Should set auth_required
	authRequired, exists := c.Get("auth_required")
	assert.True(t, exists)
	assert.Equal(t, true, authRequired)

	// Should generate CSRF token
	csrfToken, exists := c.Get("csrf_token")
	assert.True(t, exists)
	assert.NotEmpty(t, csrfToken)

	// Should NOT set authenticated
	_, exists = c.Get("authenticated")
	assert.False(t, exists)
}

func TestSoftSessionAuth_NoSession_POST(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/compose", http.NoBody)

	handler := SoftSessionAuth(store, false)
	handler(c)

	assert.True(t, c.IsAborted())
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSoftSessionAuth_InvalidToken_GET(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin", http.NoBody)
	c.Request.Header.Set("Accept", "text/html,application/xhtml+xml")
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: "bogus"})

	handler := SoftSessionAuth(store, false)
	handler(c)

	// Should NOT abort — allows handler to run
	assert.False(t, c.IsAborted())

	// Should set auth_required (stale cookie cleared, treated as unauthenticated)
	authRequired, exists := c.Get("auth_required")
	assert.True(t, exists)
	assert.Equal(t, true, authRequired)
}

func TestSoftSessionAuth_HEAD_Request(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodHead, "/compose", http.NoBody)
	c.Request.Header.Set("Accept", "text/html,application/xhtml+xml")

	handler := SoftSessionAuth(store, false)
	handler(c)

	// HEAD should behave same as GET — not abort
	assert.False(t, c.IsAborted())
	authRequired, exists := c.Get("auth_required")
	assert.True(t, exists)
	assert.Equal(t, true, authRequired)
}

// --- SoftSessionAuth: JSON-bypass regression tests (GHSA / #42) ---
//
// Before this fix, an unauthenticated GET with `Accept: application/json`
// fell through SoftSessionAuth (auth_required set, c.Next() called) and any
// downstream JSON-branching handler returned admin data with 200. These tests
// pin the corrected behavior: JSON callers get 401, no leaky body keys.
//
// HTML callers continue through the soft-fail path (TestSoftSessionAuth_NoSession_GET).

func TestSoftSessionAuth_NoSession_JSON_GET_Returns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin/drafts", http.NoBody)
	c.Request.Header.Set("Accept", "application/json")

	handler := SoftSessionAuth(store, false)
	handler(c)

	assert.True(t, c.IsAborted(), "JSON request without session must abort")
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	// Belt-and-braces: ensure no admin payload leaked into the body.
	// Bypass class is "silent fall-through serves handler data" — any of these
	// keys in the response means the regression is back.
	body := w.Body.String()
	for _, leakedKey := range []string{`"drafts"`, `"articles"`, `"goroutines"`, `"submissions"`, `"draft_count"`} {
		assert.NotContains(t, body, leakedKey, "401 body must not contain leaky admin key %q", leakedKey)
	}

	// auth_required must NOT be set — JSON callers don't get the soft-fail path
	_, authRequired := c.Get("auth_required")
	assert.False(t, authRequired, "JSON callers bypass the soft-fail path")
}

func TestSoftSessionAuth_NoSession_JSON_HEAD_Returns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodHead, "/admin/drafts", http.NoBody)
	c.Request.Header.Set("Accept", "application/json")

	handler := SoftSessionAuth(store, false)
	handler(c)

	assert.True(t, c.IsAborted())
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSoftSessionAuth_InvalidToken_JSON_GET_Returns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin/stats", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: "bogus"})
	c.Request.Header.Set("Accept", "application/json")

	handler := SoftSessionAuth(store, false)
	handler(c)

	// Stale cookie + JSON Accept → same hard fail
	assert.True(t, c.IsAborted())
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	body := w.Body.String()
	for _, leakedKey := range []string{`"memory"`, `"uptime"`, `"environment"`} {
		assert.NotContains(t, body, leakedKey)
	}
}

func TestSoftSessionAuth_ValidSession_JSON_GET_Passes(t *testing.T) {
	// Confirms the fix is targeted: authenticated JSON callers are unaffected.
	gin.SetMode(gin.TestMode)
	store := NewSessionStore()
	token, _ := store.Create("admin")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin/drafts", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: "_session", Value: token})
	c.Request.Header.Set("Accept", "application/json")

	handler := SoftSessionAuth(store, false)
	handler(c)

	assert.False(t, c.IsAborted(), "valid session JSON request must pass through")
	authenticated, _ := c.Get("authenticated")
	assert.Equal(t, true, authenticated)
}

// Accept header variants — proves we're matching loosely enough to catch
// real-world headers (browsers send long Accept lists; SDKs send q-weighted lists).
func TestSoftSessionAuth_NoSession_JSON_AcceptVariants(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name       string
		accept     string
		wantAbort  bool
		wantStatus int
	}{
		{"bare application/json", "application/json", true, http.StatusUnauthorized},
		{"with charset", "application/json; charset=utf-8", true, http.StatusUnauthorized},
		{"q-weighted multi", "text/html;q=0.9, application/json;q=1.0", true, http.StatusUnauthorized},
		{"html only", "text/html", false, 0}, // falls through to soft-fail
		// A caller that does not commit to HTML cannot render the overlay, so it is
		// refused rather than handed whatever the handler produces. This case used to
		// fall through, which is how an unauthenticated `curl /admin/metrics` — no
		// Accept header at all — got a 200 with full runtime metrics.
		{"empty", "", true, http.StatusUnauthorized},
		{"wildcard only", "*/*", true, http.StatusUnauthorized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewSessionStore()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/admin/drafts", http.NoBody)
			if tc.accept != "" {
				c.Request.Header.Set("Accept", tc.accept)
			}

			handler := SoftSessionAuth(store, false)
			handler(c)

			if tc.wantAbort {
				assert.True(t, c.IsAborted(), "Accept=%q must abort", tc.accept)
				assert.Equal(t, tc.wantStatus, w.Code)
			} else {
				assert.False(t, c.IsAborted(), "Accept=%q must fall through to soft-fail", tc.accept)
				_, authRequired := c.Get("auth_required")
				assert.True(t, authRequired)
			}
		})
	}
}

// --- isValidCSRFToken tests ---

func TestIsValidCSRFToken(t *testing.T) {
	tests := []struct {
		name  string
		token string
		want  bool
	}{
		{"valid 64-char hex", "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789", true},
		{"valid uppercase hex", "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789", true},
		{"empty string", "", false},
		{"too short", "abcdef", false},
		{"too long", "abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567890", false},
		{"non-hex chars", "xyz_ef0123456789abcdef0123456789abcdef0123456789abcdef0123456789", false},
		{"contains hyphens", "abcdef01-3456789abcdef0123456789abcdef0123456789abcdef0123456789", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidCSRFToken(tt.token))
		})
	}
}

// TestSessionStore_Shutdown_StopsCleanupGoroutine verifies the cleanup
// goroutine exits cleanly when Shutdown is called. Regression guard for the
// v3.10.3 F15 fix: prior to it, the cleanup goroutine leaked past server
// shutdown, racing against rolling restarts.
func TestSessionStore_Shutdown_StopsCleanupGoroutine(t *testing.T) {
	store := NewSessionStore()
	done := make(chan struct{})
	go func() {
		store.Shutdown()
		close(done)
	}()
	select {
	case <-done:
		// success: Shutdown returned within timeout, goroutine exited
	case <-time.After(2 * time.Second):
		t.Fatal("SessionStore.Shutdown() did not return within 2s; cleanup goroutine leaked")
	}

	// Idempotency: calling Shutdown again must not panic on a closed channel.
	assert.NotPanics(t, func() { store.Shutdown() })
}

// TestShutdownRateLimiters_StopsAllCleanupGoroutines verifies the package
// registry mechanism: multiple RateLimit instances each register their stop
// channel; ShutdownRateLimiters closes all of them in one call.
func TestShutdownRateLimiters_StopsAllCleanupGoroutines(t *testing.T) {
	// Create a few rate-limiter handlers; their cleanup goroutines spawn
	// during construction and register on the package-level slice.
	_ = RateLimit(10, time.Minute)
	_ = RateLimit(5, time.Second)
	_ = RateLimit(100, time.Hour)

	done := make(chan struct{})
	go func() {
		ShutdownRateLimiters()
		close(done)
	}()
	select {
	case <-done:
		// success
	case <-time.After(2 * time.Second):
		t.Fatal("ShutdownRateLimiters() did not return within 2s; goroutines leaked")
	}

	// Idempotency: second call should be a no-op.
	assert.NotPanics(t, ShutdownRateLimiters)
}

// The bypass this pins is the one an attacker actually runs: plain `curl` against a
// JSON admin endpoint. curl sends no Accept header, which was neither "wants JSON"
// nor anything the old check refused, so the request fell through to the handler and
// came back 200 with the payload. Exercised through a real router with a real
// handler, because the leak was never in the middleware's own response — it was in
// what ran after the middleware declined to stop it.
func TestSoftSessionAuth_NonCommittalAccept_DoesNotReachHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, tc := range []struct {
		name   string
		accept string
	}{
		{"no accept header at all (curl default)", ""},
		{"wildcard", "*/*"},
		{"unrelated type", "application/xml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewSessionStore()
			router := gin.New()
			handlerRan := false
			router.Use(SoftSessionAuth(store, false))
			router.GET("/admin/metrics", func(c *gin.Context) {
				handlerRan = true
				c.JSON(http.StatusOK, gin.H{"goroutines": 25, "memory": gin.H{"heap_alloc": 51403288}})
			})

			req := httptest.NewRequest(http.MethodGet, "/admin/metrics", http.NoBody)
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.False(t, handlerRan, "handler must not run for an unauthenticated non-HTML caller")
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			for _, leaked := range []string{"goroutines", "heap_alloc", "memory"} {
				assert.NotContains(t, w.Body.String(), leaked,
					"response must not carry admin payload key %q", leaked)
			}
		})
	}
}
