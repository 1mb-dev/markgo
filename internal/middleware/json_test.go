package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequireJSON(t *testing.T) {
	cases := []struct {
		contentType string
		want        int
	}{
		{"application/json", http.StatusOK},
		{"application/json; charset=utf-8", http.StatusOK},
		{"Application/JSON", http.StatusOK},
		{"text/plain;charset=UTF-8", http.StatusUnsupportedMediaType},
		{"application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"multipart/form-data; boundary=x", http.StatusUnsupportedMediaType},
		{"", http.StatusUnsupportedMediaType},
		{"application/json-patch+json", http.StatusUnsupportedMediaType},
	}
	for _, tc := range cases {
		t.Run(tc.contentType, func(t *testing.T) {
			ran := false
			router := setupTestRouter()
			router.POST("/x", RequireJSON(), func(c *gin.Context) {
				ran = true
				c.Status(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":1}`))
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tc.want {
				t.Errorf("status=%d want %d", w.Code, tc.want)
			}
			if ran != (tc.want == http.StatusOK) {
				t.Errorf("handler ran=%v with status %d", ran, w.Code)
			}
		})
	}
}
