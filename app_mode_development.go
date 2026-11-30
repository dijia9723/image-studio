//go:build !production

package main

const (
	appName       = "Image Studio dev"
	appInstanceID = "com.muse.imagestudio.dev"
	development   = true
)

// systemTrayEnabled 正式构建关闭窗口时隐藏到系统托盘；开发环境关闭窗口直接退出。
const systemTrayEnabled = false
