package middleware

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
)

// LimitBody caps request bodies at maxBytes, except on the exempt route paths.
// Handlers may still apply a smaller limit of their own.
func LimitBody(maxBytes int64, exempt ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && !slices.Contains(exempt, c.FullPath()) {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}
