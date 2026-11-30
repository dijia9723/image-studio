package openwith

import "github.com/gin-gonic/gin"

type Module struct {
	handler *Handler
}

func New() *Module {
	return &Module{handler: &Handler{}}
}

func (m *Module) Register(api *gin.RouterGroup) {
	group := api.Group("/open-with")
	group.GET("/pending", m.handler.Pending)
	group.GET("/file", m.handler.File)
}
