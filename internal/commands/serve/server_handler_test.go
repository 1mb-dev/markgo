package serve

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerHandler_IgnoresForwardedPrefix(t *testing.T) {
	h := serverHandler(newChainRouter(t))

	req := httptest.NewRequest(http.MethodGet, "/writing/", http.NoBody)
	req.Header.Set("X-Forwarded-Prefix", "/evil")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusMovedPermanently {
		t.Fatalf("status=%d want 301", w.Code)
	}
	if got := w.Header().Get("Location"); got != "/writing" {
		t.Errorf("Location=%q want /writing", got)
	}
}

func TestServerHandler_AbsoluteFormTargetRedirectsToPath(t *testing.T) {
	h := serverHandler(newChainRouter(t))

	req := httptest.NewRequest(http.MethodGet, "http://evil.example/writing/", http.NoBody)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusMovedPermanently {
		t.Fatalf("status=%d want 301", w.Code)
	}
	if got := w.Header().Get("Location"); got != "/writing" {
		t.Errorf("Location=%q want /writing", got)
	}
}
