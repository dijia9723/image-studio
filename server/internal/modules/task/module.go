package task

import "github.com/gin-gonic/gin"

func (s *Service) Register(api *gin.RouterGroup, imagesDir string) {
	handler := &Handler{service: s, imagesDir: imagesDir}
	group := api.Group("/tasks")
	group.GET("", handler.List)
	group.GET("/:id", handler.Get)
	group.GET("/:id/exchange", handler.Exchange)
	group.GET("/:id/exchange/request-body", handler.ExchangeRequestBody)
	group.POST("", handler.Create)
	group.POST("/batch-edit", handler.BatchEdit)
	group.POST("/:id/cancel", handler.Cancel)
	group.POST("/:id/retry", handler.Retry)
	group.DELETE("/:id", handler.Delete)
}
