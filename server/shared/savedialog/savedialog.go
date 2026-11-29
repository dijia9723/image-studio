// Package savedialog 提供由桌面端注入的原生保存对话框能力。
package savedialog

// Pick 让用户选择保存路径并返回结果。
// supported 为 false 表示当前运行环境没有原生保存对话框（例如纯 HTTP 服务模式）。
var Pick func(defaultName, ext string) (path string, supported bool, err error)
