package serve

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Uploads that are not on the image list are served as downloads the browser
// may not sniff: a .json or .xml upload is a file to save, never a page.
func TestUploads_OnlyImagesRenderInline(t *testing.T) {
	router := newChainRouter(t)
	dir := filepath.Join(os.Getenv("UPLOAD_PATH"), "post")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"data.json": "attachment",
		"feed.xml":  "attachment",
		"notes.txt": "attachment",
		"pic.png":   "inline",
		"icon.ico":  "inline",
	}
	for name := range want {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, disposition := range want {
		w := serve(router, http.MethodGet, "/uploads/post/"+name, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status=%d", name, w.Code)
		}
		if got := w.Header().Get("Content-Disposition"); got != disposition {
			t.Errorf("%s Content-Disposition=%q want %q", name, got, disposition)
		}
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s X-Content-Type-Options=%q want nosniff", name, got)
		}
	}
}
