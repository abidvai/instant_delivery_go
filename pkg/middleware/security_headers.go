package middleware

import "github.com/gin-gonic/gin"

// SecurityHeaders sets a baseline of defensive response headers on every
// request. HSTS is harmless to send even over plain HTTP in dev — browsers
// only act on it once a request actually arrives over HTTPS.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		c.Header("Referrer-Policy", "no-referrer-when-downgrade")
		c.Next()
	}
}
