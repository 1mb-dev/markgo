package serve

import "net/http"

// serverHandler drops what lets a client choose where gin's trailing-slash redirect
// points: gin prepends X-Forwarded-Prefix to Location and builds it from r.URL, which
// carries the client's scheme and host for an absolute-form request target. markgo
// builds its URLs from BASE_URL, never from either.
func serverHandler(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-Forwarded-Prefix")
		r.URL.Scheme, r.URL.Host, r.URL.Opaque = "", "", ""
		h.ServeHTTP(w, r)
	})
}
