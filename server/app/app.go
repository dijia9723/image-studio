// Package app 暴露服务端的公开启动入口，供桌面端 main 包调用。
package app

import (
	"context"
	"net"

	"image-studio/server/internal/bootstrap"
)

type App struct {
	inner *bootstrap.App
}

func New(development bool) (*App, error) {
	inner, err := bootstrap.New("", development)
	if err != nil {
		return nil, err
	}
	return &App{inner: inner}, nil
}

func (a *App) Port() int {
	return a.inner.Config.Server.Port
}

// Start 先绑定端口，避免桌面窗口在端口已被占用时误连其他实例。
func (a *App) Start(ctx context.Context) (<-chan error, error) {
	listener, err := net.Listen("tcp", a.inner.Config.Addr())
	if err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		defer close(done)
		done <- a.inner.Serve(ctx, listener)
	}()
	return done, nil
}

func (a *App) Close() error {
	return a.inner.Close()
}
