package image

import (
	"errors"
	"image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/model"
	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
	"image-studio/server/internal/shared/util"
	"image-studio/server/shared/savedialog"
)

type Handler struct {
	service *Service
}

func (h *Handler) Info(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	item, err := h.service.GetInfo(c.Request.Context(), id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Fail(c, errcode.NotFound)
		return
	}
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, item)
}

func (h *Handler) List(c *gin.Context) {
	taskID, _ := strconv.ParseInt(c.Query("task_id"), 10, 64)
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.service.List(c.Request.Context(), taskID, before, limit)
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, items)
}

// File 返回原图，供前端展示。
func (h *Handler) File(c *gin.Context) {
	item, ok := h.lookup(c)
	if !ok {
		return
	}
	if !util.WithinDir(h.service.Dir(), item.Path) {
		response.Fail(c, errcode.NotFound)
		return
	}
	c.Header("Cache-Control", "no-cache")
	if mime := mimeByExt(item.Format); mime != "application/octet-stream" {
		c.Header("Content-Type", mime)
	}
	c.File(item.Path)
}

type exportRequest struct {
	Format  string `json:"format"`
	Quality int    `json:"quality"`
	Save    bool   `json:"save"`
}

// Export 按指定格式处理图片，可直接下载或写入用户选择的位置。
func (h *Handler) Export(c *gin.Context) {
	item, ok := h.lookup(c)
	if !ok {
		return
	}
	if !util.WithinDir(h.service.Dir(), item.Path) {
		response.Fail(c, errcode.NotFound)
		return
	}
	req := exportRequest{Format: "original"}
	if c.Request.Method != http.MethodGet {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.InvalidParam)
			return
		}
	}
	asset, err := h.service.Process(c.Request.Context(), item.ID, req.Format, req.Quality)
	switch {
	case errors.Is(err, os.ErrNotExist):
		response.Fail(c, errcode.NotFound)
		return
	case errors.Is(err, ErrUnsupportedFormat):
		response.FailWithMessage(c, errcode.InvalidParam, "不支持的导出格式")
		return
	case err != nil:
		response.Fail(c, errcode.Internal)
		return
	}
	serveExport(c, asset, req.Save)
}

// ExportPreview exports an edited PNG without creating or replacing an image record.
func (h *Handler) ExportPreview(c *gin.Context) {
	const maxPreviewBytes = 128 << 20
	const maxPreviewPixels = 64 << 20
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPreviewBytes)
	if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
		response.FailWithMessage(c, errcode.InvalidParam, "无法读取预览图片")
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	format := normalizeFormat(c.PostForm("format"))
	if format == "" || format == "original" {
		response.FailWithMessage(c, errcode.InvalidParam, "不支持的导出格式")
		return
	}
	save := c.PostForm("save") == "true"
	if save && savedialog.Pick == nil {
		response.Success(c, gin.H{"saved": false, "unsupported": true})
		return
	}
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		response.FailWithMessage(c, errcode.InvalidParam, "未收到预览图片")
		return
	}
	defer file.Close()
	config, err := png.DecodeConfig(file)
	if err != nil || config.Height <= 0 || config.Width <= 0 || config.Width > maxPreviewPixels/config.Height {
		response.FailWithMessage(c, errcode.InvalidParam, "无法读取预览图片或图片尺寸过大")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	source, err := png.Decode(file)
	if err != nil {
		response.FailWithMessage(c, errcode.InvalidParam, "无法读取预览图片")
		return
	}
	name := importedName(header.Filename, "png")
	quality, _ := strconv.Atoi(c.PostForm("quality"))
	asset, err := encodeExport(source, strings.TrimSuffix(name, filepath.Ext(name)), format, quality)
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	serveExport(c, asset, save)
}

func serveExport(c *gin.Context, asset ExportAsset, save bool) {
	if !save {
		c.Header("Access-Control-Expose-Headers", "Content-Disposition")
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": asset.Name}))
		c.Data(http.StatusOK, asset.MIME, asset.Data)
		return
	}
	if savedialog.Pick == nil {
		response.Success(c, gin.H{"saved": false, "unsupported": true})
		return
	}
	path, supported, err := savedialog.Pick(asset.Name, asset.Ext)
	if err != nil {
		response.FailWithMessage(c, errcode.Internal, "无法打开保存对话框")
		return
	}
	if !supported {
		response.Success(c, gin.H{"saved": false, "unsupported": true})
		return
	}
	if path == "" {
		response.Success(c, gin.H{"saved": false, "canceled": true})
		return
	}
	if filepath.Ext(path) == "" {
		path += "." + asset.Ext
	}
	if err := os.WriteFile(path, asset.Data, 0o644); err != nil {
		response.FailWithMessage(c, errcode.Internal, "保存文件失败")
		return
	}
	response.Success(c, gin.H{"saved": true, "path": path, "format": asset.Ext})
}

// Delete 删除图片记录与本地文件。
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	path, err := h.service.Delete(c.Request.Context(), id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Fail(c, errcode.NotFound)
		return
	}
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	if util.WithinDir(h.service.Dir(), path) {
		_ = os.Remove(path)
	}
	response.Success(c, nil)
}

func (h *Handler) lookup(c *gin.Context) (model.Image, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return model.Image{}, false
	}
	item, err := h.service.Get(c.Request.Context(), id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Fail(c, errcode.NotFound)
		return model.Image{}, false
	}
	if err != nil {
		response.Fail(c, errcode.Internal)
		return model.Image{}, false
	}
	return item, true
}
