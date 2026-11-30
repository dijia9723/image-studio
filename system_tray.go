package main

import (
	"log"
	"runtime"
	"strconv"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"image-studio/server/shared/openwith"
)

const (
	startInTrayArgument = "--start-in-tray"
	autostartID         = "ImageStudio"
)

func showMainWindow(window *application.WebviewWindow) {
	window.Show()
	if window.IsMinimised() {
		window.Restore()
	}
	window.Focus()
}

func setupSystemTray(app *application.App, window *application.WebviewWindow) {
	var quitting atomic.Bool
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !quitting.Load() {
			event.Cancel()
			window.Hide()
		}
	})

	menu := app.NewMenu()
	showWindow := func() { showMainWindow(window) }
	menu.Add("显示主窗口").OnClick(func(*application.Context) { showWindow() })
	menu.Add("导入图片…").OnClick(func(*application.Context) {
		showWindow()
		paths, err := app.Dialog.OpenFile().
			AttachToWindow(window).
			SetTitle("导入图片到当前项目").
			AddFilter("图片", "*.png;*.jpg;*.jpeg;*.webp;*.gif").
			PromptForMultipleSelection()
		if err != nil {
			// Wails 的 Windows 文件选择器将取消作为内部错误返回。
			if err.Error() != "cancelled by user" {
				app.Dialog.Error().AttachToWindow(window).SetTitle("无法打开图片").SetMessage(err.Error()).Show()
			}
			return
		}
		if len(paths) > 0 {
			openwith.Push(paths...)
			notifyOpenPaths(window, false)
		}
	})

	menu.AddSeparator()
	for _, item := range []struct{ label, route string }{
		{"素材库", "/assets"},
		{"任务管理", "/history"},
		{"设置", "/settings"},
	} {
		menu.Add(item.label).OnClick(func(*application.Context) {
			showWindow()
			window.ExecJS("window.location.hash = " + strconv.Quote("#"+item.route))
		})
	}

	menu.AddSeparator()
	if runtime.GOOS == "windows" {
		addAutostartMenuItem(app, menu)
	}
	menu.Add("隐藏到托盘").OnClick(func(*application.Context) { window.Hide() })
	menu.Add("退出 Image Studio").OnClick(func(*application.Context) {
		quitting.Store(true)
		app.Quit()
	})

	tray := app.SystemTray.New().SetIcon(appIcon).SetMenu(menu)
	tray.SetTooltip("Image Studio")
	if runtime.GOOS == "windows" {
		// 主窗口保留原位置，点击托盘图标只负责恢复它。
		tray.OnClick(showWindow)
	}
}

func addAutostartMenuItem(app *application.App, menu *application.Menu) {
	enabled, err := app.Autostart.IsEnabled()
	if err != nil {
		log.Printf("读取开机自启状态失败: %v", err)
	}
	item := menu.AddCheckbox("开机自启（登录后驻留托盘）", enabled)
	item.OnClick(func(ctx *application.Context) {
		checked := ctx.IsChecked()
		err := application.InvokeSyncWithError(func() error {
			var err error
			if checked {
				err = app.Autostart.EnableWithOptions(application.AutostartOptions{
					Identifier: autostartID,
					Arguments:  []string{startInTrayArgument},
				})
			} else {
				err = app.Autostart.Disable()
			}
			if err != nil {
				item.SetChecked(!checked)
				menu.Update()
			}
			return err
		})
		if err != nil {
			app.Dialog.Error().SetTitle("无法修改开机自启").SetMessage(err.Error()).Show()
		}
	})
}
