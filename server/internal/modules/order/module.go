package order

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
	group := api.Group("/orders")
	group.GET("", m.handler.List)
}
