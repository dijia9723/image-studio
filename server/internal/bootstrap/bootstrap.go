package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"gorm.io/gorm"

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/credit"
	modelmodule "image-studio/server/internal/modules/model"
	"image-studio/server/internal/modules/task"
	"image-studio/server/internal/router"
	"image-studio/server/internal/shared/logger"
)

// App 持有服务运行所需的全部依赖。
type App struct {
	Config  config.Config
	DB      *gorm.DB
	Logger  *slog.Logger
	handler http.Handler
	runner  *task.Runner
}

// New 加载配置并初始化日志、数据库与路由。
func New(configPath string, development bool) (*App, error) {
	cfg, err := config.Load(configPath, development)
	if err != nil {
		return nil, err
	}
	return NewWithConfig(cfg)
}

// NewWithConfig 使用给定配置初始化应用，便于测试注入。
func NewWithConfig(cfg config.Config) (*App, error) {
	log := logger.New(cfg.Server.Mode)

	if err := os.MkdirAll(cfg.Storage.Images, 0o755); err != nil {
		return nil, err
	}
	db, err := model.Open(cfg.Storage.Database)
	if err != nil {
		return nil, err
	}
	models := modelmodule.NewService(db, cfg.Generation)
	models.SetCodexBaseURL(cfg.LocalCodexBaseURL())
	tasks := task.NewService(db, models)
	initialize := func() error {
		if err := model.Migrate(db); err != nil {
			return err
		}
		if err := models.SeedCustom(context.Background(), cfg.Generation); err != nil {
			return err
		}
		if err := credit.ProvisionRedeemCodes(db, cfg.Credits.RedeemCodes); err != nil {
			return err
		}
		return tasks.Recover(context.Background())
	}
	if err := initialize(); err != nil {
		if sqlDB, closeErr := db.DB(); closeErr == nil {
			_ = sqlDB.Close()
		}
		return nil, err
	}

	runner := task.NewRunner(db, cfg.Storage.Images, models, log, cfg.Generation.UpstreamTimeout)
	handler := router.New(router.Deps{DB: db, Logger: log, Config: cfg, Models: models, Tasks: tasks, Runner: runner})
	return &App{Config: cfg, DB: db, Logger: log, handler: handler, runner: runner}, nil
}

func (a *App) Handler() http.Handler {
	return a.handler
}

// Start 启动 HTTP 服务与任务执行器，ctx 取消时优雅退出。
func (a *App) Start(ctx context.Context) error {
	listener, err := net.Listen("tcp", a.Config.Addr())
	if err != nil {
		return err
	}
	return a.Serve(ctx, listener)
}

func (a *App) Serve(ctx context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	runnerDone := make(chan struct{})
	go func() {
		defer close(runnerDone)
		a.runner.Run(ctx)
	}()
	defer func() {
		cancel()
		<-runnerDone
	}()

	server := &http.Server{
		Addr:              a.Config.Addr(),
		Handler:           a.handler,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	a.Logger.Info("http server started", "addr", a.Config.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (a *App) Close() error {
	sqlDB, err := a.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
