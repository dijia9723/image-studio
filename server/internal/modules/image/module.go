package image

import (
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Module struct {
	handler *Handler
}

func New(db *gorm.DB, dir string) *Module {
	_ = os.MkdirAll(dir, 0o755)
	return &Module{handler: &Handler{service: NewService(db, dir)}}
}

func (m *Module) Register(api *gin.RouterGroup) {
	api.POST("/projects/:id/images/import", m.handler.Import)
	group := api.Group("/images")
	group.GET("", m.handler.List)
	group.POST("", m.handler.Create)
	group.GET("/:id", m.handler.Info)
	group.GET("/:id/file", m.handler.File)
	group.PUT("/:id/file", m.handler.ReplaceFile)
	group.GET("/:id/export", m.handler.Export)
	group.POST("/:id/export", m.handler.Export)
	group.POST("/export-preview", m.handler.ExportPreview)
	group.POST("/export-batch", m.handler.ExportBatch)
	group.DELETE("/:id", m.handler.Delete)
}
