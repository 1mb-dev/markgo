package serve

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

func newDevRouter(t *testing.T, admin bool) (*gin.Engine, *middleware.SessionStore) {
	t.Helper()
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("GIN_MODE", "")
	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD", "")
	if admin {
		t.Setenv("ADMIN_USERNAME", "admin")
		t.Setenv("ADMIN_PASSWORD", "correct-horse-battery-staple")
	}
	t.Setenv("ARTICLES_PATH", t.TempDir())
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	t.Setenv("STATIC_PATH", "")
	t.Setenv("TEMPLATES_PATH", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	router, _, store, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatalf("setupServer: %v", err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)
	return router, store
}

var debugPaths = []string{"/debug/config", "/debug/pprof/", "/debug/pprof/cmdline"}

// ENVIRONMENT defaults to development, so "development only" is no gate on its
// own: without admin credentials the debug routes must not exist.
func TestDebug_AbsentWithoutAdminCredentials(t *testing.T) {
	router, _ := newDevRouter(t, false)
	for _, p := range debugPaths {
		if w := serve(router, http.MethodGet, p, nil); w.Code != http.StatusNotFound {
			t.Errorf("GET %s status=%d want 404", p, w.Code)
		}
	}
}

func TestDebug_AdminOnlyAndNeverStored(t *testing.T) {
	router, store := newDevRouter(t, true)
	token, err := store.Create("admin")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range debugPaths {
		if w := serve(router, http.MethodGet, p, nil); w.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without a session status=%d want 401", p, w.Code)
		}
		req := httptest.NewRequest(http.MethodGet, p, http.NoBody)
		req.AddCookie(&http.Cookie{Name: "_session", Value: token})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("GET %s with a session status=%d want 200", p, w.Code)
		}
		if got := w.Header().Get("Cache-Control"); got != "no-cache, no-store, must-revalidate" {
			t.Errorf("GET %s Cache-Control=%q want no-store", p, got)
		}
	}
}
