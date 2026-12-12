package serve

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// ENVIRONMENT defaults to development, so a deployment that never sets it but
// serves https must still mark its cookies Secure.
func TestSecureCookies_FollowHTTPSBaseURL(t *testing.T) {
	router := newAdminRouterEnv(t, "development")

	page := serve(router, http.MethodGet, "/", nil)
	token, ok := csrfCookie(page.Header())
	if !ok {
		t.Fatal("GET / set no _csrf cookie")
	}
	assertSecure(t, "_csrf", page.Header())

	form := url.Values{"username": {"admin"}, "password": {"correct-horse-battery-staple"}, "_csrf": {token}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "_csrf", Value: token})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther && w.Code != http.StatusFound {
		t.Fatalf("POST /login status=%d: %s", w.Code, w.Body.String())
	}
	assertSecure(t, "_session", w.Header())
}

func assertSecure(t *testing.T, name string, h http.Header) {
	t.Helper()
	for _, sc := range h.Values("Set-Cookie") {
		if strings.HasPrefix(sc, name+"=") {
			if !strings.Contains(sc, "; Secure") {
				t.Errorf("%s cookie without Secure: %q", name, sc)
			}
			return
		}
	}
	t.Errorf("no %s Set-Cookie in %q", name, h.Values("Set-Cookie"))
}
