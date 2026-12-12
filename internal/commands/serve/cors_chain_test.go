package serve

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

const (
	allowedOrigin    = "https://a.example"
	disallowedOrigin = "https://evil.example"
	precompressedCSS = "/static/css/main.css"
)

// newChainRouter builds the production router through setupServer, so CORS runs
// in its real position ahead of the static precompress handler and renderHTML.
// Unit tests on either middleware alone cannot see one overwrite the other's Vary.
func newChainRouter(t *testing.T) *gin.Engine {
	t.Helper()
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("GIN_MODE", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", allowedOrigin)
	t.Setenv("ARTICLES_PATH", t.TempDir())
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	t.Setenv("STATIC_PATH", "")
	t.Setenv("TEMPLATES_PATH", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	router, _, _, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatalf("setupServer: %v", err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)
	return router
}

func serve(router *gin.Engine, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, http.NoBody)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func accessControlHeaders(h http.Header) []string {
	var names []string
	for k := range h {
		if strings.HasPrefix(k, "Access-Control-") {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	return names
}

func assertVary(t *testing.T, w *httptest.ResponseRecorder, want ...string) {
	t.Helper()
	if got := w.Header().Values("Vary"); !slices.Equal(got, want) {
		t.Errorf("Vary=%q want %q", got, want)
	}
}

func TestCORSChain_AllowedOriginOnPrecompressedAsset(t *testing.T) {
	router := newChainRouter(t)
	h := map[string]string{"Origin": allowedOrigin, "Accept-Encoding": "br"}

	w := serve(router, http.MethodGet, precompressedCSS, h)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", w.Code)
	}
	if got := w.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding=%q want br (asset must come from the precompress handler)", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("Access-Control-Allow-Origin=%q want %q", got, allowedOrigin)
	}
	assertVary(t, w, "Origin", "Accept-Encoding")

	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag on precompressed asset")
	}
	h["If-None-Match"] = etag
	w = serve(router, http.MethodGet, precompressedCSS, h)
	if w.Code != http.StatusNotModified {
		t.Fatalf("revalidation status=%d want 304", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("304 Access-Control-Allow-Origin=%q want %q", got, allowedOrigin)
	}
	assertVary(t, w, "Origin", "Accept-Encoding")
}

func TestCORSChain_DisallowedOriginGetsNoCORSHeaders(t *testing.T) {
	router := newChainRouter(t)
	for _, path := range []string{"/", "/feed.xml", precompressedCSS} {
		w := serve(router, http.MethodGet, path, map[string]string{"Origin": disallowedOrigin})
		if w.Code != http.StatusOK {
			t.Fatalf("%s status=%d want 200", path, w.Code)
		}
		if got := accessControlHeaders(w.Header()); len(got) != 0 {
			t.Errorf("%s sent %v to a disallowed origin", path, got)
		}
		if !slices.Contains(w.Header().Values("Vary"), "Origin") {
			t.Errorf("%s Vary=%q must include Origin", path, w.Header().Values("Vary"))
		}
	}
}

func TestCORSChain_NoOriginStillVariesOnOrigin(t *testing.T) {
	router := newChainRouter(t)
	w := serve(router, http.MethodGet, "/", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", w.Code)
	}
	if got := accessControlHeaders(w.Header()); len(got) != 0 {
		t.Errorf("sent %v with no Origin", got)
	}
	assertVary(t, w, "Origin")
}

// No preflight is granted to any origin: only simple requests (credential-less
// GETs, in practice) are readable cross-origin, and an OPTIONS request is an
// ordinary request that routing and rate limiting see like any other.
func TestCORSChain_NoPreflightGrant(t *testing.T) {
	t.Setenv("RATE_LIMIT_GENERAL_REQUESTS", "2")
	router := newChainRouter(t)
	preflight := func(origin string) *httptest.ResponseRecorder {
		return serve(router, http.MethodOptions, "/", map[string]string{
			"Origin":                         origin,
			"Access-Control-Request-Method":  "POST",
			"Access-Control-Request-Headers": "Content-Type",
		})
	}

	for _, origin := range []string{allowedOrigin, disallowedOrigin} {
		w := preflight(origin)
		if w.Code < 300 {
			t.Errorf("%s preflight status=%d, want a failure", origin, w.Code)
		}
		for _, k := range []string{"Access-Control-Allow-Methods", "Access-Control-Allow-Headers", "Access-Control-Max-Age"} {
			if got := w.Header().Get(k); got != "" {
				t.Errorf("%s preflight %s=%q", origin, k, got)
			}
		}
	}
	if w := preflight(allowedOrigin); w.Code != http.StatusTooManyRequests {
		t.Errorf("third OPTIONS status=%d want 429: OPTIONS must count against the rate limit", w.Code)
	}
}

func TestCORSChain_AllowedOriginGetsOnlyAllowOrigin(t *testing.T) {
	router := newChainRouter(t)
	w := serve(router, http.MethodGet, "/", map[string]string{"Origin": allowedOrigin})
	if got := accessControlHeaders(w.Header()); !slices.Equal(got, []string{"Access-Control-Allow-Origin"}) {
		t.Errorf("allowed origin got %v, want only Access-Control-Allow-Origin", got)
	}
}

func TestCORSChain_DevelopmentAddsNoOrigins(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("ARTICLES_PATH", t.TempDir())
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	router, _, _, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)

	for _, origin := range []string{"http://localhost:3000", "http://127.0.0.1:3001"} {
		w := serve(router, http.MethodGet, "/", map[string]string{"Origin": origin})
		if got := accessControlHeaders(w.Header()); len(got) != 0 {
			t.Errorf("development granted %s: %v", origin, got)
		}
	}
}

func TestCORSChain_HTMLRevalidatesWithOrigin(t *testing.T) {
	router := newChainRouter(t)
	h := map[string]string{"Origin": allowedOrigin}

	w := serve(router, http.MethodGet, "/", h)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", w.Code)
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag on HTML")
	}
	assertVary(t, w, "Origin")

	// The HTML ETag covers the session's _csrf token, so revalidation must send
	// the cookie back, as a browser does.
	var cookies []string
	for _, c := range w.Result().Cookies() {
		cookies = append(cookies, c.Name+"="+c.Value)
	}
	h["Cookie"] = strings.Join(cookies, "; ")
	h["If-None-Match"] = etag
	w = serve(router, http.MethodGet, "/", h)
	if w.Code != http.StatusNotModified {
		t.Fatalf("revalidation status=%d want 304", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("304 Access-Control-Allow-Origin=%q want %q", got, allowedOrigin)
	}
	assertVary(t, w, "Origin")
}
