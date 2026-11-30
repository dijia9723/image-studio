package image

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"image-studio/server/internal/model"
	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
	"image-studio/server/internal/shared/util"
)

// Create 保存裁剪、旋转、翻转后的图片副本，并沿用原图的任务与项目归属。
func (h *Handler) Create(c *gin.Context) {
	sourceID, _, file, ok := h.bindUpload(c)
	if !ok {
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	defer file.Close()
	item, err := h.service.createDerived(c.Request.Context(), sourceID, file)
	switch {
	case errors.Is(err, errImportTooLarge), errors.Is(err, errImportFormat):
		response.FailWithMessage(c, errcode.InvalidParam, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Fail(c, errcode.NotFound)
	case err != nil:
		response.Fail(c, errcode.Internal)
	default:
		response.Success(c, item)
	}
}

// ReplaceFile 用编辑后的内容覆盖原图文件与图片属性。
func (h *Handler) ReplaceFile(c *gin.Context) {
	item, ok := h.lookup(c)
	if !ok {
		return
	}
	if !util.WithinDir(h.service.Dir(), item.Path) {
		response.Fail(c, errcode.NotFound)
		return
	}
	_, _, file, ok := h.bindUpload(c)
	if !ok {
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	defer file.Close()
	updated, err := h.service.replaceFile(c.Request.Context(), item, file)
	switch {
	case errors.Is(err, errImportTooLarge), errors.Is(err, errImportFormat):
		response.FailWithMessage(c, errcode.InvalidParam, err.Error())
	case err != nil:
		response.Fail(c, errcode.Internal)
	default:
		response.Success(c, updated)
	}
}

// bindUpload 读取 multipart 中的图片与可选的 source_id。
func (h *Handler) bindUpload(c *gin.Context) (int64, string, io.ReadCloser, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBytes+(64<<10))
	if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.FailWithMessage(c, errcode.InvalidParam, errImportTooLarge.Error())
		} else {
			response.FailWithMessage(c, errcode.InvalidParam, "无法读取上传表单")
		}
		return 0, "", nil, false
	}
	sourceID, _ := strconv.ParseInt(c.PostForm("source_id"), 10, 64)
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		_ = c.Request.MultipartForm.RemoveAll()
		response.FailWithMessage(c, errcode.InvalidParam, "请选择要保存的图片")
		return 0, "", nil, false
	}
	return sourceID, header.Filename, file, true
}

func (s *Service) createDerived(ctx context.Context, sourceID int64, source io.Reader) (item model.Image, err error) {
	data, info, format, err := readImageUpload(source)
	if err != nil {
		return item, err
	}
	var origin model.Image
	if sourceID > 0 {
		if err := s.db.WithContext(ctx).First(&origin, sourceID).Error; err != nil {
			return item, err
		}
	}
	file, err := os.CreateTemp(s.dir, "edit-*."+format)
	if err != nil {
		return item, err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(file.Name())
		}
	}()
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		return item, err
	}
	if err = file.Close(); err != nil {
		return item, err
	}
	now := time.Now().Format(time.RFC3339Nano)
	item = model.Image{
		FileName: derivedName(origin.FileName, format), Path: file.Name(), Format: format,
		Width: info.Width, Height: info.Height, Size: int64(len(data)), CreatedAt: now,
	}
	if origin.TaskID != nil {
		item.TaskID = origin.TaskID
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		if sourceID <= 0 {
			return nil
		}
		var links []model.ProjectImage
		if err := tx.Where("image_id = ?", sourceID).Find(&links).Error; err != nil {
			return err
		}
		for _, link := range links {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&model.ProjectImage{ProjectID: link.ProjectID, ImageID: item.ID, CreatedAt: now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Project{}).Where("id = ?", link.ProjectID).
				Update("updated_at", now).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return item, err
	}
	return s.GetInfo(ctx, item.ID)
}

func (s *Service) replaceFile(ctx context.Context, item model.Image, source io.Reader) (model.Image, error) {
	data, info, format, err := readImageUpload(source)
	if err != nil {
		return item, err
	}
	temp, err := os.CreateTemp(s.dir, "edit-*."+format)
	if err != nil {
		return item, err
	}
	if _, err = temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(temp.Name())
		return item, err
	}
	if err = temp.Close(); err != nil {
		_ = os.Remove(temp.Name())
		return item, err
	}
	if err = os.Rename(temp.Name(), item.Path); err != nil {
		_ = os.Remove(temp.Name())
		return item, err
	}
	err = s.db.WithContext(ctx).Model(&model.Image{}).Where("id = ?", item.ID).Updates(map[string]any{
		"file_name": replaceExtension(item.FileName, format),
		"width":     info.Width,
		"height":    info.Height,
		"format":    format,
		"size":      int64(len(data)),
	}).Error
	if err != nil {
		return item, err
	}
	return s.GetInfo(ctx, item.ID)
}

// readImageUpload 校验上传的图片并统一格式名。
func readImageUpload(source io.Reader) ([]byte, image.Config, string, error) {
	data, err := io.ReadAll(io.LimitReader(source, maxImportBytes+1))
	if err != nil {
		return nil, image.Config{}, "", err
	}
	if len(data) > maxImportBytes {
		return nil, image.Config{}, "", errImportTooLarge
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || info.Width <= 0 || info.Height <= 0 {
		return nil, image.Config{}, "", errImportFormat
	}
	switch format {
	case "jpeg":
		format = "jpg"
	case "png", "webp", "gif":
	default:
		return nil, image.Config{}, "", errImportFormat
	}
	return data, info, format, nil
}

// derivedName 在原图文件名后追加“-编辑”，没有原图时使用统一名称。
func derivedName(sourceName, format string) string {
	name := filepath.Base(strings.ReplaceAll(sourceName, "\\", "/"))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "image"
	}
	return name + "-编辑." + format
}

// replaceExtension 保证文件名扩展名与新内容格式一致。
func replaceExtension(name, format string) string {
	if name == "" {
		return "image." + format
	}
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, "."+format) || (format == "jpg" && strings.EqualFold(ext, ".jpeg")) {
		return name
	}
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem = "image"
	}
	return stem + "." + format
}
