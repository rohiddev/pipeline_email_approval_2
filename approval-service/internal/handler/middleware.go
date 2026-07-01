package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware enforces X-Api-Key header on internal API routes.
// This prevents arbitrary callers from creating requests or querying statuses.
func AuthMiddleware(expectedKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-Api-Key")
		if key == "" || key != expectedKey {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "missing or invalid X-Api-Key",
			})
			return
		}
		c.Next()
	}
}
