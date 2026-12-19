package serve

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

// STATIC_PATH pointed at a project root holds .env and .git. The overlay serves
// operator assets, never dotfiles: those paths fall through to the embedded
// tree, which has none.
func TestStaticOverlay_NeverServesDotfiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		".env":           "ADMIN_PASSWORD=secret",
		".git/config":    "[core]",
		"css/.hidden":    "hidden",
		"css/custom.css": "body{color:red}",
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("GIN_MODE", "")
	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("ARTICLES_PATH", t.TempDir())
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	t.Setenv("STATIC_PATH", root)
	t.Setenv("TEMPLATES_PATH", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	router, _, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatalf("setupServer: %v", err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)

	for _, p := range []string{"/static/.env", "/static/.git/config", "/static/css/.hidden"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			if w := serve(router, method, p, nil); w.Code != http.StatusNotFound {
				t.Errorf("%s %s status=%d want 404 (body %q)", method, p, w.Code, w.Body.String())
			}
		}
	}
	if w := serve(router, http.MethodGet, "/static/css/custom.css", nil); w.Code != http.StatusOK || w.Body.String() != files["css/custom.css"] {
		t.Errorf("operator asset status=%d body=%q, want 200 with the overlay file", w.Code, w.Body.String())
	}
}
