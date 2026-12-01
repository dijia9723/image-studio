package modelmodule

import "github.com/gin-gonic/gin"

func (s *Service) Register(api *gin.RouterGroup) {
	handler := &Handler{service: s}
	group := api.Group("/models")
	group.GET("", handler.List)
	group.POST("", handler.Save)
	group.PUT("/order", handler.Reorder)
	group.PUT("/:id", handler.Save)
	group.PATCH("/:id/visibility", handler.SetVisibility)
	group.DELETE("/:id", handler.Delete)
	providers := api.Group("/providers")
	providers.GET("", handler.ListProviders)
	providers.POST("", handler.SaveProvider)
	providers.PUT("/order", handler.ReorderProviders)
	providers.POST("/:id/sync-models", handler.SyncProviderModels)
	providers.PUT("/:id", handler.SaveProvider)
	providers.DELETE("/:id", handler.DeleteProvider)
}
