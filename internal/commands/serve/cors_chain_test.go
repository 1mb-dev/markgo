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

func TestCORSChain_Preflight(t *testing.T) {
	router := newChainRouter(t)
	preflight := func(origin string) *httptest.ResponseRecorder {
		return serve(router, http.MethodOptions, "/", map[string]string{
			"Origin":                        origin,
			"Access-Control-Request-Method": "POST",
		})
	}

	w := preflight(allowedOrigin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("allowed preflight status=%d want 204", w.Code)
	}
	for k, want := range map[string]string{
		"Access-Control-Allow-Origin":  allowedOrigin,
		"Access-Control-Allow-Methods": "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		"Access-Control-Allow-Headers": "Origin, Content-Type, Accept, Authorization, X-Request-ID, X-CSRF-Token",
		"Access-Control-Max-Age":       "86400",
	} {
		if got := w.Header().Get(k); got != want {
			t.Errorf("allowed preflight %s=%q want %q", k, got, want)
		}
	}

	w = preflight(disallowedOrigin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("disallowed preflight status=%d want 204", w.Code)
	}
	if got := accessControlHeaders(w.Header()); len(got) != 0 {
		t.Errorf("disallowed preflight sent %v", got)
	}
	assertVary(t, w, "Origin")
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
