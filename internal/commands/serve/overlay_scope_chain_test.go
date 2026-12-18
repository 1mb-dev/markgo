package serve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

// setupWithPaths runs the real startup path with the given directories and
// returns its error.
func setupWithPaths(t *testing.T, static, articles, uploads string) error {
	t.Helper()
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("GIN_MODE", "")
	t.Setenv("BASE_URL", "https://blog.example")
	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("ARTICLES_PATH", articles)
	t.Setenv("UPLOAD_PATH", uploads)
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	t.Setenv("STATIC_PATH", static)
	t.Setenv("TEMPLATES_PATH", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	_, _, err = setupServer(cfg, discardLogger())
	t.Cleanup(middleware.ShutdownRateLimiters)
	return err
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}
	return path
}

// A STATIC_PATH that holds the articles or uploads tree would serve drafts
// raw and uploads inline under /static, so startup refuses it.
func TestStartup_RefusesOverlayHoldingContent(t *testing.T) {
	t.Run("project root holds articles", func(t *testing.T) {
		root := t.TempDir()
		articles := mkdir(t, filepath.Join(root, "articles"))
		err := setupWithPaths(t, root, articles, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "ARTICLES_PATH") {
			t.Fatalf("want an ARTICLES_PATH error, got %v", err)
		}
	})

	t.Run("STATIC_PATH is the articles directory", func(t *testing.T) {
		articles := t.TempDir()
		err := setupWithPaths(t, articles, articles, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "ARTICLES_PATH") {
			t.Fatalf("want an ARTICLES_PATH error, got %v", err)
		}
	})

	t.Run("uploads not created yet", func(t *testing.T) {
		root := t.TempDir()
		err := setupWithPaths(t, root, t.TempDir(), filepath.Join(root, "uploads"))
		if err == nil || !strings.Contains(err.Error(), "UPLOAD_PATH") {
			t.Fatalf("want an UPLOAD_PATH error, got %v", err)
		}
	})

	t.Run("articles reached through a symlink", func(t *testing.T) {
		root := t.TempDir()
		target := mkdir(t, filepath.Join(root, "content"))
		link := filepath.Join(t.TempDir(), "articles")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlink: %v", err)
		}
		err := setupWithPaths(t, root, link, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "ARTICLES_PATH") {
			t.Fatalf("want an ARTICLES_PATH error, got %v", err)
		}
	})

	t.Run("relative paths from the working directory", func(t *testing.T) {
		root := t.TempDir()
		mkdir(t, filepath.Join(root, "articles"))
		t.Chdir(root)
		err := setupWithPaths(t, ".", "./articles", "./uploads")
		if err == nil || !strings.Contains(err.Error(), "ARTICLES_PATH") {
			t.Fatalf("want an ARTICLES_PATH error, got %v", err)
		}
	})

	t.Run("STATIC_PATH spelled in another case", func(t *testing.T) {
		root := t.TempDir()
		articles := mkdir(t, filepath.Join(root, "articles"))
		upper := strings.ToUpper(root)
		a, errA := os.Stat(root)
		b, errB := os.Stat(upper)
		if errA != nil || errB != nil || !os.SameFile(a, b) {
			t.Skip("case-sensitive filesystem")
		}
		err := setupWithPaths(t, upper, articles, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "ARTICLES_PATH") {
			t.Fatalf("want an ARTICLES_PATH error, got %v", err)
		}
	})

	t.Run("assets directory beside the content starts", func(t *testing.T) {
		root := t.TempDir()
		static := mkdir(t, filepath.Join(root, "static"))
		articles := mkdir(t, filepath.Join(root, "articles"))
		if err := setupWithPaths(t, static, articles, filepath.Join(root, "uploads")); err != nil {
			t.Fatalf("setupServer: %v", err)
		}
	})

	t.Run("missing STATIC_PATH starts", func(t *testing.T) {
		root := t.TempDir()
		articles := mkdir(t, filepath.Join(root, "articles"))
		if err := setupWithPaths(t, filepath.Join(articles, "nope"), articles, t.TempDir()); err != nil {
			t.Fatalf("setupServer: %v", err)
		}
	})
}
