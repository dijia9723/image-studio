package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/config"
	"image-studio/server/internal/modules/credit"
	"image-studio/server/internal/modules/image"
	"image-studio/server/internal/modules/model"
	"image-studio/server/internal/modules/openwith"
	"image-studio/server/internal/modules/order"
	"image-studio/server/internal/modules/project"
	"image-studio/server/internal/modules/task"
	"image-studio/server/internal/modules/translate"
	"image-studio/server/internal/router/middleware"
	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Deps struct {
	DB     *gorm.DB
	Logger *slog.Logger
	Config config.Config
	Models *modelmodule.Service
	Tasks  *task.Service
	Runner *task.Runner
}

// New 注册中间件与全部业务模块路由。
func New(deps Deps) *gin.Engine {
	if deps.Config.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	engine.Use(
		middleware.Recovery(deps.Logger),
		middleware.Logger(deps.Logger),
		middleware.CORS(deps.Config.Server.AllowOrigins),
	)

	api := engine.Group("/api")
	api.GET("/health", func(c *gin.Context) {
		response.Success(c, gin.H{"status": "ok", "app": deps.Config.App.Name})
	})

	creditModule := credit.New(deps.DB)
	creditModule.Register(api)
	deps.Models.Register(api)
	deps.Tasks.Register(api, deps.Config.Storage.Images)
	if deps.Config.LocalCodexBaseURL() != "" {
		deps.Runner.RegisterCodexAPI(engine.Group("/v1"))
	}
	image.New(deps.DB, deps.Config.Storage.Images).Register(api)
	order.New(deps.DB).Register(api)
	project.New(deps.DB).Register(api)
	openwith.New().Register(api)
	translate.New().Register(api)

	engine.NoRoute(func(c *gin.Context) {
		response.Fail(c, errcode.NotFound)
	})

	return engine
}
