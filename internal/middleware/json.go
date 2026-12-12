package middleware

import (
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
)

// RequireJSON answers 415 to a request whose body is not labeled
// application/json. ShouldBindJSON ignores Content-Type, and a cross-origin
// text/plain POST is a CORS simple request the browser sends without a
// preflight, so without this a public JSON endpoint takes writes from any
// site's visitors. Mount it ahead of the rate limiter: a rejected request
// must not spend the visitor's quota.
func RequireJSON() gin.HandlerFunc {
	return func(c *gin.Context) {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			c.AbortWithStatusJSON(http.StatusUnsupportedMediaType, gin.H{"error": "Content-Type must be application/json"})
			return
		}
		c.Next()
	}
}
