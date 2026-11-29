package image

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
	"image-studio/server/shared/savedialog"
)

func (h *Handler) ExportBatch(c *gin.Context) {
	req := struct {
		exportRequest
		IDs []int64 `json:"image_ids"`
	}{exportRequest: exportRequest{Format: "original"}}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) < 2 {
		response.FailWithMessage(c, errcode.InvalidParam, "请选择至少两张图片")
		return
	}
	seen := make(map[int64]bool, len(req.IDs))
	for _, id := range req.IDs {
		if id < 1 || seen[id] {
			response.FailWithMessage(c, errcode.InvalidParam, "所选图片编号无效或重复")
			return
		}
		seen[id] = true
	}
	if normalizeFormat(req.Format) == "" {
		response.FailWithMessage(c, errcode.InvalidParam, "不支持的导出格式")
		return
	}

	const name = "image-studio-export.zip"
	dir, destination := "", ""
	if req.Save {
		if savedialog.Pick == nil {
			response.Success(c, gin.H{"saved": false, "unsupported": true})
			return
		}
		selection, supported, err := savedialog.Pick(name, "zip")
		switch {
		case err != nil:
			response.FailWithMessage(c, errcode.Internal, "无法打开保存对话框")
			return
		case !supported:
			response.Success(c, gin.H{"saved": false, "unsupported": true})
			return
		case selection == "":
			response.Success(c, gin.H{"saved": false, "canceled": true})
			return
		}
		destination = selection
		if !strings.EqualFold(filepath.Ext(destination), ".zip") {
			destination += ".zip"
		}
		dir = filepath.Dir(destination)
	}

	file, err := os.CreateTemp(dir, ".image-studio-export-*.zip")
	if err != nil {
		response.FailWithMessage(c, errcode.Internal, "无法创建导出文件")
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := h.service.writeZIP(c.Request.Context(), file, req.IDs, req.Format, req.Quality); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, os.ErrNotExist) {
			response.FailWithMessage(c, errcode.NotFound, "所选图片已被移除或无法读取")
		} else {
			response.FailWithMessage(c, errcode.Internal, "打包图片失败")
		}
		return
	}

	if destination != "" {
		if err := file.Close(); err != nil {
			response.FailWithMessage(c, errcode.Internal, "保存压缩包失败")
			return
		}
		if err := os.Rename(file.Name(), destination); err != nil {
			response.FailWithMessage(c, errcode.Internal, "保存压缩包失败")
			return
		}
		response.Success(c, gin.H{"saved": true, "path": destination, "format": "zip"})
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Access-Control-Expose-Headers", "Content-Disposition")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeContent(c.Writer, c.Request, name, time.Time{}, file)
}

func (s *Service) writeZIP(ctx context.Context, target io.Writer, ids []int64, format string, quality int) error {
	archive := zip.NewWriter(target)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		asset, err := s.Process(ctx, id, format, quality)
		if err != nil {
			return err
		}
		name := path.Base(strings.ReplaceAll(asset.Name, "\\", "/"))
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%d-%s", id, name), Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err := entry.Write(asset.Data); err != nil {
			return err
		}
	}
	return archive.Close()
}
