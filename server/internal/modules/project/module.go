package project

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Module struct {
	handler *Handler
}

func New(db *gorm.DB) *Module {
	return &Module{handler: &Handler{service: NewService(db)}}
}

func (m *Module) Register(api *gin.RouterGroup) {
	group := api.Group("/projects")
	group.GET("", m.handler.List)
	group.POST("", m.handler.Create)
	group.DELETE("/:id", m.handler.Delete)
	group.GET("/:id/images", m.handler.Images)
	group.POST("/:id/images", m.handler.AddImage)
	group.DELETE("/:id/images/:image_id", m.handler.RemoveImage)
}
