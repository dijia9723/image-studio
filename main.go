package main

import (
	"context"
	"embed"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	serverapp "image-studio/server/app"
	"image-studio/server/shared/openwith"
	"image-studio/server/shared/savedialog"
)

// 前端构建产物会嵌入桌面程序。
//
//go:embed all:frontend/dist
var assets embed.FS

//go:embed frontend/public/image-studio-logo.png
var appIcon []byte

func main() {
	// 资源管理器通过“打开方式”传入的路径需要在切换工作目录前解析。
	launchArgs := os.Args[1:]
	launchPaths := openwith.ExistingPaths(launchArgs, "")

	var app *serverapp.App
	var mainWindow *application.WebviewWindow

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverDone := make(chan struct{})

	wailsApp := application.New(application.Options{
		Name:        appName,
		Description: "基于生图大模型的图片编辑工作台",
		Icon:        appIcon,
		Windows: application.WindowsOptions{
			WebviewUserDataPath: developmentWebViewPath(),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appInstanceID,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				// Wails 会把第二实例的完整参数转发过来，首项是程序自身路径。
				args := data.Args
				if len(args) > 1 {
					args = args[1:]
				} else {
					args = nil
				}
				paths := openwith.ExistingPaths(args, data.WorkingDir)
				if startsInTray(args, paths) {
					return
				}
				openwith.Push(paths...)
				application.InvokeAsync(func() {
					showMainWindow(mainWindow)
					if len(paths) > 0 {
						notifyOpenPaths(mainWindow, false)
					}
				})
			},
		},
		OnShutdown: func() {
			stop()
			<-serverDone
			if app != nil {
				_ = app.Close()
			}
		},
	})
	useAppDirectory()

	if len(launchPaths) > 0 {
		openwith.Push(launchPaths...)
	}

	var err error
	app, err = serverapp.New(development)
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}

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

	server, err := app.Start(ctx)
	if err != nil {
		_ = app.Close()
		log.Fatalf("无法启动本地 HTTP 服务（端口 %d）: %v", app.Port(), err)
	}
	go func() {
		defer close(serverDone)
		if err := <-server; err != nil {
			log.Printf("HTTP 服务异常退出: %v", err)
		}
	}()

	windowOptions := desktopWindowOptions(app.Port())
	windowOptions.Hidden = startsInTray(launchArgs, launchPaths)
	mainWindow = wailsApp.Window.NewWithOptions(windowOptions)

	// Windows 的 WebView2 不会把外部拖入文件的字节暴露给 DOM，只能拿到文件路径。
	// 因此桌面端统一走原生拖放路径，再复用“打开方式”的读取与导入逻辑。
	mainWindow.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		paths := event.Context().DroppedFiles()
		if len(paths) == 0 {
			return
		}
		log.Printf("检测到拖入 %d 个文件或文件夹", len(paths))
		openwith.Push(paths...)
		edit := false
		if details := event.Context().DropTargetDetails(); details != nil && len(paths) == 1 {
			_, edit = details.Attributes["data-edit-drop-target"]
		}
		notifyOpenPaths(mainWindow, edit)
	})

	// 正式构建关闭窗口时隐藏到系统托盘，只有从托盘菜单退出才真正结束进程；开发环境直接退出。
	if systemTrayEnabled {
		setupSystemTray(wailsApp, mainWindow)
	}

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func startsInTray(args, paths []string) bool {
	return systemTrayEnabled && len(paths) == 0 && slices.Contains(args, startInTrayArgument)
}

func notifyOpenPaths(window *application.WebviewWindow, edit bool) {
	window.ExecJS(`window.dispatchEvent(new CustomEvent('image-studio:open-paths',{detail:{edit:` + strconv.FormatBool(edit) + `}}))`)
}

func desktopWindowOptions(apiPort int) application.WebviewWindowOptions {
	// Windows uses COLORREF (BGR). These match the foreground, muted foreground and border of the workspace.
	caption := uint32(0x151110)
	activeText := uint32(0xf0eae9)
	inactiveText := uint32(0x9d8d8a)
	border := uint32(0x282423)
	params := url.Values{"api-port": {strconv.Itoa(apiPort)}}
	if runtime.GOOS == "windows" {
		params.Set("native-titlebar", "1")
	}
	if development {
		params.Set("app-dev", "1")
	}
	return application.WebviewWindowOptions{
		Title:            appName,
		Width:            1440,
		Height:           900,
		MinWidth:         1080,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(16, 17, 21),
		// Windows 通过 Wails 原生拖放事件提供文件路径（WebView2 不向 DOM 暴露拖入文件的字节）。
		EnableFileDrop: runtime.GOOS == "windows",
		URL:            "/?" + params.Encode(),
		Windows: application.WindowsWindow{
			Theme: application.Dark,
			CustomTheme: application.ThemeSettings{
				DarkModeActive:   &application.WindowTheme{TitleBarColour: &caption, TitleTextColour: &activeText, BorderColour: &border},
				DarkModeInactive: &application.WindowTheme{TitleBarColour: &caption, TitleTextColour: &inactiveText, BorderColour: &border},
			},
		},
	}
}

func developmentWebViewPath() string {
	if development && runtime.GOOS == "windows" {
		if cache, err := os.UserCacheDir(); err == nil {
			return filepath.Join(cache, appName, "WebView2")
		}
	}
	return ""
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
