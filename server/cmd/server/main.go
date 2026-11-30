package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"image-studio/server/internal/bootstrap"
)

func main() {
	configPath := flag.String("config", "", "覆盖当前环境的配置文件路径")
	development := flag.Bool("dev", false, "使用开发环境配置")
	flag.Parse()

	app, err := bootstrap.New(*configPath, *development)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	defer app.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Start(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP 服务异常退出: %v", err)
	}
}
