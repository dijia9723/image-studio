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

	"image-studio/server/internal/model"
	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

const maxImportBytes = 20 << 20

var (
	errImportTooLarge = errors.New("单张图片最大 20 MB")
	errImportFormat   = errors.New("请选择可读取的 PNG、JPEG、WebP 或 GIF 图片")
	errImportTask     = errors.New("请选择当前项目中的任务")
)

func (h *Handler) Import(c *gin.Context) {
	projectID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || projectID <= 0 {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBytes+(64<<10))
	if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.FailWithMessage(c, errcode.InvalidParam, errImportTooLarge.Error())
		} else {
			response.FailWithMessage(c, errcode.InvalidParam, "无法读取导入表单")
		}
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	var taskID int64
	if raw := c.PostForm("task_id"); raw != "" {
		taskID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || taskID <= 0 {
			response.FailWithMessage(c, errcode.InvalidParam, errImportTask.Error())
			return
		}
	}
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		response.FailWithMessage(c, errcode.InvalidParam, "请选择要导入的图片")
		return
	}
	defer file.Close()
	item, err := h.service.importToProject(c.Request.Context(), projectID, taskID, c.PostForm("name"), header.Filename, file)
	switch {
	case errors.Is(err, errImportTooLarge), errors.Is(err, errImportFormat), errors.Is(err, errImportTask):
		response.FailWithMessage(c, errcode.InvalidParam, err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Fail(c, errcode.NotFound)
	case err != nil:
		response.Fail(c, errcode.Internal)
	default:
		response.Success(c, item)
	}
}

func (s *Service) importToProject(ctx context.Context, projectID, taskID int64, taskName, filename string, source io.Reader) (item model.Image, err error) {
	data, err := io.ReadAll(io.LimitReader(source, maxImportBytes+1))
	if err != nil {
		return item, err
	}
	if len(data) > maxImportBytes {
		return item, errImportTooLarge
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || info.Width <= 0 || info.Height <= 0 {
		return item, errImportFormat
	}
	switch format {
	case "jpeg":
		format = "jpg"
	case "png", "webp", "gif":
	default:
		return item, errImportFormat
	}
	file, err := os.CreateTemp(s.dir, "import-*."+format)
	if err != nil {
		return item, err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(file.Name())
		}
	}()
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return item, err
	}
	now := time.Now().Format(time.RFC3339Nano)
	item = model.Image{
		FileName: importedName(filename, format), Path: file.Name(), Format: format,
		Width: info.Width, Height: info.Height, Size: int64(len(data)), CreatedAt: now,
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project := tx.Model(&model.Project{}).Where("id = ?", projectID).Update("updated_at", now)
		if project.Error != nil {
			return project.Error
		}
		if project.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		var task model.Task
		if taskID == 0 {
			name := strings.TrimSpace(taskName)
			if name == "" {
				name = item.FileName
			}
			task = model.NewImportTask(projectID, name, now)
			if err := tx.Create(&task).Error; err != nil {
				return err
			}
		} else {
			err := tx.Where("project_id = ?", projectID).First(&task, taskID).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errImportTask
			}
			if err != nil {
				return err
			}
			if err := tx.Model(&task).Update("updated_at", now).Error; err != nil {
				return err
			}
		}
		if task.Type == model.TaskTypeImport {
			item.TaskID = &task.ID
		}
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		if item.TaskID == nil {
			if err := tx.Create(&model.TaskImage{TaskID: task.ID, ImageID: item.ID}).Error; err != nil {
				return err
			}
		}
		return tx.Create(&model.ProjectImage{ProjectID: projectID, ImageID: item.ID, CreatedAt: now}).Error
	})
	return item, err
}

func importedName(name, format string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, "."+format) || (format == "jpg" && strings.EqualFold(ext, ".jpeg")) {
		return name
	}
	stem := strings.TrimRight(strings.TrimSuffix(name, ext), ". ")
	if stem == "" || stem == string(filepath.Separator) {
		stem = "image"
	}
	return stem + "." + format
}
