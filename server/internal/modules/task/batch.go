package task

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/model"
	"image-studio/server/internal/shared/util"
)

func (h *Handler) BatchEdit(c *gin.Context) {
	req := c.Request
	req.Body = http.MaxBytesReader(c.Writer, req.Body, 512<<20)
	if err := req.ParseMultipartForm(2 << 20); err != nil {
		taskResponse(c, nil, invalid("批量编辑表单无效或文件过大"))
		return
	}
	defer req.MultipartForm.RemoveAll()

	var ids []int64
	if err := json.Unmarshal([]byte(c.PostForm("image_ids")), &ids); err != nil || len(ids) < 2 {
		taskResponse(c, nil, invalid("请选择至少两张图片"))
		return
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id < 1 || seen[id] {
			taskResponse(c, nil, invalid("所选图片编号无效或重复"))
			return
		}
		seen[id] = true
	}

	projectID, _ := strconv.ParseInt(c.PostForm("project_id"), 10, 64)
	modelID, _ := strconv.ParseInt(c.PostForm("model_id"), 10, 64)
	if modelID == 0 {
		taskResponse(c, nil, invalid("请选择模型"))
		return
	}
	options := createRequest{ProjectID: projectID, ModelID: modelID, Prompt: c.PostForm("prompt"), Params: c.PostForm("params")}
	items, err := h.service.createBatchEdit(req.Context(), options, ids, func(item model.Image) (model.TaskInput, error) {
		return h.readBatchEditInput(req, item)
	})
	taskResponse(c, items, err)
}

func (s *Service) createBatchEdit(ctx context.Context, options createRequest, ids []int64, readInput func(model.Image) (model.TaskInput, error)) ([]model.Task, error) {
	items := make([]model.Task, 0, len(ids))
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, id := range ids {
			var source model.Image
			if err := tx.First(&source, id).Error; err != nil {
				return err
			}
			input, err := readInput(source)
			if err != nil {
				return err
			}
			item, err := s.createTx(tx, options.ProjectID, options.ModelID, options.Prompt, options.Params, input)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return nil
	})
	return items, err
}

func (h *Handler) readBatchEditInput(req *http.Request, item model.Image) (model.TaskInput, error) {
	if !util.WithinDir(h.imagesDir, item.Path) {
		return model.TaskInput{}, gorm.ErrRecordNotFound
	}
	file, err := os.Open(item.Path)
	if errors.Is(err, os.ErrNotExist) {
		return model.TaskInput{}, gorm.ErrRecordNotFound
	}
	if err != nil {
		return model.TaskInput{}, err
	}
	defer file.Close()
	input, dimensions, err := readEditImage(file)
	if err != nil {
		return input, err
	}
	mask, _, err := req.FormFile("mask_" + strconv.FormatInt(item.ID, 10))
	if errors.Is(err, http.ErrMissingFile) {
		return input, nil
	}
	if err != nil {
		return input, invalid("读取蒙版失败")
	}
	defer mask.Close()
	err = readEditMask(&input, dimensions, mask)
	return input, err
}
