package serve

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// publicPaths are the only responses a shared cache may keep. Everything else,
// error pages included, revalidates: a 404 or a /health snapshot cached for an
// hour is stale, and a cached Set-Cookie is replayed to other visitors.
var publicPaths = []string{
	"/static/img/icon-192x192.png",
	"/static/fonts/inter/inter-latin.woff2",
	"/uploads/post/pic.png",
	"/sw.js",
	"/favicon.ico",
	"/robots.txt",
	"/humans.txt",
	"/manifest.json",
	"/feed.xml",
	"/feed.json",
	"/sitemap.xml",
}

func isPublic(h http.Header) bool {
	return strings.Contains(h.Get("Cache-Control"), "public")
}

// revalidates is the default half: no Cache-Control at all lets a shared cache
// store the response heuristically, so "not public" is not enough.
func revalidates(cc string) bool {
	return !strings.Contains(cc, "public") && (strings.Contains(cc, "no-cache") || strings.Contains(cc, "no-store"))
}

func TestCacheControl_PublicOnlyWhereOptedIn(t *testing.T) {
	router := newAdminRouter(t)
	upload := filepath.Join(os.Getenv("UPLOAD_PATH"), "post", "pic.png")
	if err := os.MkdirAll(filepath.Dir(upload), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upload, []byte("\x89PNG\r\n\x1a\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	allowed := map[string]bool{}
	for _, p := range publicPaths {
		allowed[p] = true
		w := serve(router, http.MethodGet, p, nil)
		if w.Code >= 400 {
			t.Errorf("GET %s status=%d; the allowlist entry must exist", p, w.Code)
			continue
		}
		if !isPublic(w.Header()) {
			t.Errorf("GET %s Cache-Control=%q, want public", p, w.Header().Get("Cache-Control"))
		}
		if sc := w.Header().Values("Set-Cookie"); len(sc) > 0 {
			t.Errorf("GET %s is public and sets cookies %q", p, sc)
		}
	}

	paths := []string{"/static/css/main.css", "/static/img/missing.png", "/uploads/post/missing.png", "/no-such-page"}
	for _, r := range router.Routes() {
		if r.Method == http.MethodGet && !strings.ContainsAny(r.Path, ":*") && !allowed[r.Path] {
			paths = append(paths, r.Path)
		}
	}
	for _, p := range paths {
		w := serve(router, http.MethodGet, p, nil)
		if cc := w.Header().Get("Cache-Control"); !revalidates(cc) {
			t.Errorf("GET %s (status %d) Cache-Control=%q, want no-cache or no-store", p, w.Code, cc)
		}
	}

	w := post(t, router, "/contact", "text/plain", amaBody)
	if w.Code != http.StatusUnsupportedMediaType || isPublic(w.Header()) {
		t.Errorf("POST /contact text/plain status=%d Cache-Control=%q", w.Code, w.Header().Get("Cache-Control"))
	}
}

func TestCacheControl_RateLimitedResponseIsNotPublic(t *testing.T) {
	t.Setenv("RATE_LIMIT_GENERAL_REQUESTS", "1")
	router := newAdminRouter(t)

	serve(router, http.MethodGet, "/robots.txt", nil)
	w := serve(router, http.MethodGet, "/robots.txt", nil)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second request status=%d want 429", w.Code)
	}
	if isPublic(w.Header()) {
		t.Errorf("429 Cache-Control=%q, want not public", w.Header().Get("Cache-Control"))
	}
}

// A response that sets a cookie is never for a shared cache: no-cache alone lets
// one store it and replay the cookie to every visitor after a 304.
func TestCacheControl_SetCookieIsPrivate(t *testing.T) {
	router := newAdminRouter(t)

	var paths []string
	for _, r := range router.Routes() {
		if r.Method == http.MethodGet && !strings.ContainsAny(r.Path, ":*") {
			paths = append(paths, r.Path)
		}
	}
	cookied := 0
	check := func(label string, h http.Header) {
		if len(h.Values("Set-Cookie")) == 0 {
			return
		}
		cookied++
		if cc := h.Get("Cache-Control"); !strings.Contains(cc, "private") && !strings.Contains(cc, "no-store") {
			t.Errorf("%s sets a cookie with Cache-Control=%q, want private or no-store", label, cc)
		}
	}
	for _, p := range paths {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			check(method+" "+p, serve(router, method, p, nil).Header())
		}
	}

	first := serve(router, http.MethodGet, "/", nil)
	cookie, ok := csrfCookie(first.Header())
	if !ok {
		t.Fatal("GET / set no _csrf cookie; the admin router should render one")
	}
	again := serve(router, http.MethodGet, "/", map[string]string{
		"Cookie":        "_csrf=" + cookie,
		"If-None-Match": first.Header().Get("ETag"),
	})
	if again.Code != http.StatusNotModified {
		t.Fatalf("revalidation status=%d want 304", again.Code)
	}
	check("304 /", again.Header())
	if cookied == 0 {
		t.Fatal("no response set a cookie; the check proved nothing")
	}
}

// Without admin no page sets a cookie, so pages stay plain no-cache: private
// would only stop shared caches from revalidating public HTML.
func TestCacheControl_CookielessPageIsNotPrivate(t *testing.T) {
	router := newChainRouter(t)
	w := serve(router, http.MethodGet, "/", nil)
	if sc := w.Header().Values("Set-Cookie"); len(sc) > 0 {
		t.Fatalf("GET / without admin sets cookies %q", sc)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET / Cache-Control=%q, want no-cache", cc)
	}
}
