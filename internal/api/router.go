package api

import (
	"github.com/gin-gonic/gin"
)

// Router sets up Gin routes for the search API.
func Router(h *Handler) *gin.Engine {
	r := gin.Default()
	r.POST("/search", h.Search)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})
	r.GET("/ready", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ready"})
	})
	return r
}
