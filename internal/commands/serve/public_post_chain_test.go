package serve

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const amaBody = `{"name":"Visitor","question":"What does a cross-origin page get to write here?"}`

func post(t *testing.T, router http.Handler, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Origin", disallowedOrigin)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func articleFiles(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(os.Getenv("ARTICLES_PATH"))
	if err != nil {
		t.Fatalf("read articles dir: %v", err)
	}
	return len(entries)
}

// A text/plain POST is one a browser sends cross-origin without a preflight, so
// CORS never gets to refuse it. The public JSON endpoints must refuse it
// themselves, before the handler writes anything.
func TestPublicPosts_RefuseCrossOriginSimpleRequests(t *testing.T) {
	router := newChainRouter(t)

	for _, path := range []string{"/ama/submit", "/contact"} {
		w := post(t, router, path, "text/plain;charset=UTF-8", amaBody)
		if w.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s text/plain status=%d want 415", path, w.Code)
		}
	}
	if n := articleFiles(t); n != 0 {
		t.Fatalf("text/plain AMA submission wrote %d file(s)", n)
	}

	w := post(t, router, "/ama/submit", "application/json", amaBody)
	if w.Code != http.StatusOK {
		t.Fatalf("application/json AMA status=%d want 200: %s", w.Code, w.Body.String())
	}
	if n := articleFiles(t); n != 1 {
		t.Errorf("application/json AMA submission wrote %d file(s), want 1", n)
	}
}
