package main

import (
	"context"
	"embed"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	serverapp "image-studio/server/app"
	"image-studio/server/shared/savedialog"
)

// 前端构建产物会嵌入桌面程序。
//
//go:embed all:frontend/dist
var assets embed.FS

//go:embed frontend/public/image-studio-logo.png
var appIcon []byte

func main() {
	useAppDirectory()
	app, err := serverapp.New("server/config/config.yaml")
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverDone := make(chan struct{})

	wailsApp := application.New(application.Options{
		Name:        "Image Studio",
		Description: "基于生图大模型的图片编辑工作台",
		Icon:        appIcon,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: func() {
			stop()
			<-serverDone
			_ = app.Close()
		},
	})

	// 桌面端注入原生保存对话框；服务端模式下保持为空并使用浏览器下载。
	savedialog.Pick = func(defaultName, ext string) (string, bool, error) {
		dialog := wailsApp.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
			Title:    "导出图片",
			Filename: defaultName,
		})
		switch strings.ToLower(ext) {
		case "jpg", "jpeg":
			dialog.AddFilter("JPEG 图片", "*.jpg;*.jpeg")
		case "png":
			dialog.AddFilter("PNG 图片", "*.png")
		case "webp":
			dialog.AddFilter("WebP 图片", "*.webp")
		case "gif":
			dialog.AddFilter("GIF 图片", "*.gif")
		case "zip":
			dialog.AddFilter("ZIP 压缩包", "*.zip")
		}
		dialog.AddFilter("所有文件", "*.*")
		path, err := dialog.PromptForSingleSelection()
		return path, true, err
	}

	go func() {
		defer close(serverDone)
		if err := app.Start(ctx); err != nil {
			log.Printf("HTTP 服务异常退出: %v", err)
		}
	}()

	mainWindow := wailsApp.Window.NewWithOptions(desktopWindowOptions())

	// 关闭窗口时隐藏到系统托盘，只有从托盘菜单退出才真正结束进程。
	var quitting atomic.Bool
	mainWindow.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		event.Cancel()
		mainWindow.Hide()
	})

	trayMenu := application.NewMenu()
	trayMenu.Add("显示主窗口").OnClick(func(*application.Context) {
		mainWindow.Show().Focus()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("退出 Image Studio").OnClick(func(*application.Context) {
		quitting.Store(true)
		wailsApp.Quit()
	})

	tray := wailsApp.SystemTray.New()
	tray.SetIcon(appIcon)
	tray.SetTooltip("Image Studio")
	tray.AttachWindow(mainWindow)
	tray.SetMenu(trayMenu)

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func desktopWindowOptions() application.WebviewWindowOptions {
	// Windows uses COLORREF (BGR). These match the foreground, muted foreground and border of the workspace.
	caption := uint32(0x151110)
	activeText := uint32(0xf0eae9)
	inactiveText := uint32(0x9d8d8a)
	border := uint32(0x282423)
	startURL := "/"
	if runtime.GOOS == "windows" {
		startURL = "/?native-titlebar=1"
	}
	return application.WebviewWindowOptions{
		Title:            "Image Studio",
		Width:            1440,
		Height:           900,
		MinWidth:         1080,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(16, 17, 21),
		// Windows exposes file and directory drops through WebView2's DOM events.
		EnableFileDrop: runtime.GOOS == "windows",
		URL:            startURL,
		Windows: application.WindowsWindow{
			Theme: application.Dark,
			CustomTheme: application.ThemeSettings{
				DarkModeActive:   &application.WindowTheme{TitleBarColour: &caption, TitleTextColour: &activeText, BorderColour: &border},
				DarkModeInactive: &application.WindowTheme{TitleBarColour: &caption, TitleTextColour: &inactiveText, BorderColour: &border},
			},
		},
	}
}

func useAppDirectory() {
	// 优先使用可执行文件所在目录（或上一级）的配置。这样安装版始终读写自己的
	// server/data，不会因为从开发目录启动而误用开发环境的数据。
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		for _, candidate := range []string{dir, filepath.Dir(dir)} {
			if info, err := os.Stat(filepath.Join(candidate, "server", "config")); err == nil && info.IsDir() {
				if err := os.Chdir(candidate); err != nil {
					log.Printf("无法定位工作台配置目录: %v", err)
				}
				return
			}
		}
	}
	// 开发模式：可执行文件附近没有配置时，沿用当前工作目录。
}
