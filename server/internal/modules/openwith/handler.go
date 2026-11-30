package openwith

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
	shared "image-studio/server/shared/openwith"
)

type Handler struct{}

// Pending 返回本次“打开方式”传入的文件与文件夹，交由前端复用拖拽导入逻辑。
func (h *Handler) Pending(c *gin.Context) {
	entries, unreadable := shared.Entries()
	response.Success(c, gin.H{"entries": entries, "unreadable": unreadable})
}

// File 读取待导入范围内的单个文件内容。
func (h *Handler) File(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	if !shared.Authorized(path) {
		response.FailWithMessage(c, errcode.InvalidParam, "无权访问该文件")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		response.FailWithMessage(c, errcode.NotFound, "文件不存在或无法读取")
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		response.FailWithMessage(c, errcode.InvalidParam, "不是有效的文件")
		return
	}
	http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), file)
}
