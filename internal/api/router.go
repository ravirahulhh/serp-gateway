package api

import (
	_ "serp-proxy/docs" // Swagger generated docs

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// Router sets up Gin routes for the search API.
func Router(h *Handler) *gin.Engine {
	r := gin.Default()
	r.POST("/search", h.Search)
	r.GET("/health", h.Health)
	r.GET("/ready", h.Ready)
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	return r
}
