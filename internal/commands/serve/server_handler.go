package serve

import "net/http"

// serverHandler drops X-Forwarded-Prefix before gin sees it: gin's trailing-slash
// redirect prepends the header to Location, so any client could point a redirect
// at a path of its choosing. markgo builds its URLs from BASE_URL, never this header.
func serverHandler(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-Forwarded-Prefix")
		h.ServeHTTP(w, r)
	})
}
