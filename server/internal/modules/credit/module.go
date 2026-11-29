package credit

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Module struct {
	service *Service
	handler *Handler
}

func New(db *gorm.DB) *Module {
	service := NewService(db)
	return &Module{service: service, handler: &Handler{service: service}}
}

// Service 暴露给其他模块使用，例如生成任务扣除积分。
func (m *Module) Service() *Service {
	return m.service
}

func (m *Module) Register(api *gin.RouterGroup) {
	group := api.Group("/credits")
	group.GET("", m.handler.Balance)
	group.GET("/logs", m.handler.Logs)
	group.POST("/redeem", m.handler.Redeem)
}
