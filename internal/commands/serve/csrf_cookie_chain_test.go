package serve

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

// newAdminRouter builds the production router with admin credentials set, the
// configuration in which pages render a login form and so carry a CSRF token.
func newAdminRouter(t *testing.T) *gin.Engine {
	t.Helper()
	return newAdminRouterEnv(t, "production")
}

func newAdminRouterEnv(t *testing.T, environment string) *gin.Engine {
	t.Helper()
	t.Setenv("ENVIRONMENT", environment)
	t.Setenv("GIN_MODE", "")
	t.Setenv("BASE_URL", "https://blog.example")
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASSWORD", "correct-horse-battery-staple")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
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

func csrfCookie(w http.Header) (string, bool) {
	for _, sc := range w.Values("Set-Cookie") {
		if v, ok := strings.CutPrefix(sc, "_csrf="); ok {
			v, _, _ = strings.Cut(v, ";")
			return v, true
		}
	}
	return "", false
}

var metaCSRF = regexp.MustCompile(`<meta name="csrf-token" content="([0-9a-f]+)">`)

// A shared cache stores a public response with its Set-Cookie and replays it to
// every visitor, logged-in admin included, which desyncs their token.
func TestCSRFCookie_NeverOnPublicResponses(t *testing.T) {
	router := newAdminRouter(t)

	paths := []string{"/static/css/main.css", "/static/js/app.js", "/static/img/icon-192x192.png"}
	for _, r := range router.Routes() {
		if r.Method == http.MethodGet && !strings.ContainsAny(r.Path, ":*") {
			paths = append(paths, r.Path)
		}
	}

	public := 0
	for _, p := range paths {
		w := serve(router, http.MethodGet, p, nil)
		if !strings.Contains(w.Header().Get("Cache-Control"), "public") {
			continue
		}
		public++
		if _, ok := csrfCookie(w.Header()); ok {
			t.Errorf("GET %s: Cache-Control %q with a _csrf Set-Cookie", p, w.Header().Get("Cache-Control"))
		}
	}
	if public == 0 {
		t.Fatal("no public responses checked; the route walk is broken")
	}
}

func TestCSRFCookie_PageMintsTheTokenItRenders(t *testing.T) {
	router := newAdminRouter(t)

	w := serve(router, http.MethodGet, "/", nil)
	cookie, ok := csrfCookie(w.Header())
	if !ok {
		t.Fatalf("GET / set no _csrf cookie; Set-Cookie=%q", w.Header().Values("Set-Cookie"))
	}
	m := metaCSRF.FindStringSubmatch(w.Body.String())
	if m == nil {
		t.Fatal("GET / rendered no csrf-token meta")
	}
	if m[1] != cookie {
		t.Errorf("meta token %q != cookie %q", m[1], cookie)
	}
}

func TestCSRFCookie_PageKeepsAValidCookie(t *testing.T) {
	router := newAdminRouter(t)
	existing := strings.Repeat("ab", 32)

	w := serve(router, http.MethodGet, "/", map[string]string{"Cookie": "_csrf=" + existing})
	m := metaCSRF.FindStringSubmatch(w.Body.String())
	if len(m) < 2 || m[1] != existing {
		t.Fatalf("meta token=%v want %q", m, existing)
	}
	if cookie, ok := csrfCookie(w.Header()); !ok || cookie != existing {
		t.Errorf("_csrf refresh=%q (set=%v) want %q", cookie, ok, existing)
	}
	if n := len(w.Header().Values("Set-Cookie")); n != 1 {
		t.Errorf("%d Set-Cookie headers, want 1: %q", n, w.Header().Values("Set-Cookie"))
	}
}
