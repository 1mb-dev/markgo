package serve

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
	"github.com/1mb-dev/markgo/web"
)

const overlayDraft = "---\ntitle: secret draft\ndraft: true\ntype: ama\nasker_email: reader@example.com\n---\n\nunpublished\n"

func mkdir(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(p, 0o750); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	mkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func overlayServer(t *testing.T, static, articles, uploads string) http.Handler {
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
	router, _, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatalf("setupServer: %v", err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)
	return router
}

func status(h http.Handler, p string) int {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, http.NoBody))
	return w.Code
}

// STATIC_PATH can hold, or reach through a symlink or a mount, the articles
// tree, uploads or logs. /static must serve none of them, however reached.
func TestStaticOverlay_ServesOnlyAssets(t *testing.T) {
	t.Run("project root", func(t *testing.T) {
		root := t.TempDir()
		articles := mkdir(t, filepath.Join(root, "articles"))
		writeFile(t, filepath.Join(articles, "2026-12-19-secret.md"), overlayDraft)
		writeFile(t, filepath.Join(root, "uploads", "post", "1-x-ab.foo"), "<html><form>x</form></html>")
		writeFile(t, filepath.Join(root, "uploads", "post", "1-x-ab.ehtml"), "<html></html>")
		writeFile(t, filepath.Join(root, "uploads", "post", "1-pic-ab.png"), "png")
		h := overlayServer(t, root, articles, filepath.Join(root, "uploads"))
		for _, p := range []string{"/static/articles/2026-12-19-secret.md", "/static/uploads/post/1-x-ab.foo", "/static/uploads/post/1-x-ab.ehtml"} {
			if got := status(h, p); got != http.StatusNotFound {
				t.Errorf("GET %s = %d, want 404", p, got)
			}
		}
		if got := status(h, "/static/uploads/post/1-pic-ab.png"); got != http.StatusOK {
			t.Errorf("an image is an asset: GET = %d, want 200", got)
		}
	})

	t.Run("symlink inside STATIC_PATH", func(t *testing.T) {
		root := t.TempDir()
		static := mkdir(t, filepath.Join(root, "static"))
		articles := mkdir(t, filepath.Join(root, "articles"))
		uploads := mkdir(t, filepath.Join(root, "uploads"))
		writeFile(t, filepath.Join(articles, "2026-12-19-secret.md"), overlayDraft)
		writeFile(t, filepath.Join(uploads, "x.html"), "<html></html>")
		if err := os.Symlink(articles, filepath.Join(static, "content")); err != nil {
			t.Skipf("symlink: %v", err)
		}
		if err := os.Symlink(uploads, filepath.Join(static, "u")); err != nil {
			t.Fatal(err)
		}
		h := overlayServer(t, static, articles, uploads)
		for _, p := range []string{"/static/content/2026-12-19-secret.md", "/static/u/x.html"} {
			if got := status(h, p); got != http.StatusNotFound {
				t.Errorf("GET %s = %d, want 404", p, got)
			}
		}
	})

	t.Run("uploads created through a symlinked parent", func(t *testing.T) {
		root := t.TempDir()
		static := mkdir(t, filepath.Join(root, "static"))
		sub := mkdir(t, filepath.Join(static, "sub"))
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(sub, link); err != nil {
			t.Skipf("symlink: %v", err)
		}
		h := overlayServer(t, static, mkdir(t, filepath.Join(root, "articles")), filepath.Join(link, "uploads"))
		writeFile(t, filepath.Join(link, "uploads", "post", "1-x-ab.foo"), "<html></html>")
		if got := status(h, "/static/sub/uploads/post/1-x-ab.foo"); got != http.StatusNotFound {
			t.Errorf("GET = %d, want 404", got)
		}
	})

	t.Run("STATIC_PATH inside UPLOAD_PATH", func(t *testing.T) {
		root := t.TempDir()
		uploads := mkdir(t, filepath.Join(root, "uploads"))
		static := mkdir(t, filepath.Join(uploads, "assets"))
		h := overlayServer(t, static, mkdir(t, filepath.Join(root, "articles")), uploads)
		writeFile(t, filepath.Join(static, "1-x-ab.foo"), "<html></html>")
		if got := status(h, "/static/1-x-ab.foo"); got != http.StatusNotFound {
			t.Errorf("GET = %d, want 404", got)
		}
	})

	t.Run("log file under STATIC_PATH", func(t *testing.T) {
		root := t.TempDir()
		static := mkdir(t, filepath.Join(root, "site"))
		writeFile(t, filepath.Join(static, "logs", "markgo.log"), `{"msg":"Failed login attempt","username":"x"}`)
		h := overlayServer(t, static, mkdir(t, filepath.Join(root, "articles")), filepath.Join(root, "uploads"))
		if got := status(h, "/static/logs/markgo.log"); got != http.StatusNotFound {
			t.Errorf("GET = %d, want 404", got)
		}
	})

	t.Run("articles in a dot-directory start and stay hidden", func(t *testing.T) {
		root := t.TempDir()
		static := mkdir(t, filepath.Join(root, "site"))
		articles := mkdir(t, filepath.Join(static, ".content"))
		writeFile(t, filepath.Join(articles, "2026-12-19-secret.md"), overlayDraft)
		h := overlayServer(t, static, articles, filepath.Join(root, "uploads"))
		if got := status(h, "/static/.content/2026-12-19-secret.md"); got != http.StatusNotFound {
			t.Errorf("GET = %d, want 404", got)
		}
	})
}

// Every asset type the configuration docs tell an operator to overlay still
// serves from STATIC_PATH, with nosniff.
func TestStaticOverlay_ServesDocumentedAssets(t *testing.T) {
	root := t.TempDir()
	static := mkdir(t, filepath.Join(root, "static"))
	files := []string{
		"css/themes/probe.css", "js/extra.js", "fonts/face.woff2", "fonts/face.woff",
		"img/favicon.svg", "img/favicon-32x32.png", "img/banners/a.jpg", "img/banners/b.webp",
		"img/banners/c.avif", "img/x.gif", "img/y.ico", "data.json", "notes.txt",
	}
	for _, f := range files {
		writeFile(t, filepath.Join(static, f), "overlay")
	}
	h := overlayServer(t, static, mkdir(t, filepath.Join(root, "articles")), filepath.Join(root, "uploads"))
	for _, f := range files {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/static/"+f, http.NoBody))
		if w.Code != http.StatusOK || w.Body.String() != "overlay" {
			t.Errorf("GET /static/%s = %d %q, want the overlay file", f, w.Code, w.Body.String())
		}
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET /static/%s X-Content-Type-Options = %q, want nosniff", f, got)
		}
	}
}

// An operator can shadow any file markgo ships, so every embedded extension
// must be an asset type.
func TestAssetExtensions_CoverEmbeddedTree(t *testing.T) {
	err := fs.WalkDir(web.Assets, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !assetExtensions[strings.ToLower(path.Ext(p))] {
			t.Errorf("%s: extension not in assetExtensions, so an overlay cannot shadow it", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
