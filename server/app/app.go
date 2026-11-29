// Package app 暴露服务端的公开启动入口，供桌面端 main 包调用。
package app

import (
	"context"

	"image-studio/server/internal/bootstrap"
)

type App struct {
	inner *bootstrap.App
}

func New(configPath string) (*App, error) {
	inner, err := bootstrap.New(configPath)
	if err != nil {
		return nil, err
	}
	return &App{inner: inner}, nil
}

func (a *App) Start(ctx context.Context) error {
	return a.inner.Start(ctx)
}

func (a *App) Close() error {
	return a.inner.Close()
}
