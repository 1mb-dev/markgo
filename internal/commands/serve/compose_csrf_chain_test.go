package serve

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

var formCSRF = regexp.MustCompile(`<input type="hidden" name="_csrf" value="([0-9a-f]+)">`)

func postForm(router *gin.Engine, path string, form url.Values, cookies map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for name, value := range cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func sessionCookie(h http.Header) string {
	for _, sc := range h.Values("Set-Cookie") {
		if v, ok := strings.CutPrefix(sc, "_session="); ok {
			v, _, _ = strings.Cut(v, ";")
			return v
		}
	}
	return ""
}

// A compose form re-rendered after a validation error must carry the token its
// own response sets as the cookie, or the operator's resubmit gets 403.
func TestComposeCSRF_ReRenderedFormResubmits(t *testing.T) {
	router := newAdminRouter(t)

	page := serve(router, http.MethodGet, "/", nil)
	token, ok := csrfCookie(page.Header())
	if !ok {
		t.Fatal("GET / set no _csrf cookie")
	}
	login := postForm(router, "/login",
		url.Values{"username": {"admin"}, "password": {"correct-horse-battery-staple"}, "_csrf": {token}},
		map[string]string{"_csrf": token})
	session := sessionCookie(login.Header())
	if session == "" {
		t.Fatalf("POST /login status=%d set no _session", login.Code)
	}

	jar := map[string]string{"_csrf": token, "_session": session}
	formToken := token
	for attempt := 1; attempt <= 2; attempt++ {
		w := postForm(router, "/compose", url.Values{"content": {""}, "_csrf": {formToken}}, jar)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("attempt %d: POST /compose status=%d, want 400 (validation error)", attempt, w.Code)
		}
		if c, ok := csrfCookie(w.Header()); ok {
			jar["_csrf"] = c
		}
		m := formCSRF.FindStringSubmatch(w.Body.String())
		if m == nil {
			t.Fatalf("attempt %d: re-rendered form carries no _csrf field", attempt)
		}
		formToken = m[1]
		if formToken != jar["_csrf"] {
			t.Errorf("attempt %d: form token %q, cookie %q", attempt, formToken, jar["_csrf"])
		}
	}
}
