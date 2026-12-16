package middleware

import "github.com/gin-gonic/gin"

// SecurityHeaders adds headers that make browsers safer. nosniff matters most for
// uploaded images: a browser must never treat them as anything else.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Next()
	}
}
