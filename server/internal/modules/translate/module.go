package translate

import "github.com/gin-gonic/gin"

type Module struct {
	service *Service
	handler *Handler
}

func New() *Module {
	service := NewService()
	return &Module{service: service, handler: &Handler{service: service}}
}

func (m *Module) Register(api *gin.RouterGroup) {
	api.POST("/translate", m.handler.Translate)
}
