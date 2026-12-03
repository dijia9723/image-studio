package task

import (
	"bytes"
	"errors"
	"image"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/credit"
	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Handler struct {
	service   *Service
	imagesDir string
}

func (h *Handler) List(c *gin.Context) {
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	projectID, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	tasks, err := h.service.List(c.Request.Context(), c.Query("status"), before, projectID, limit)
	taskResponse(c, tasks, err)
}

func (h *Handler) Get(c *gin.Context) {
	if id := taskID(c); id > 0 {
		item, err := h.service.Get(c.Request.Context(), id)
		taskResponse(c, item, err)
	}
}

func (h *Handler) Delete(c *gin.Context) {
	if id := taskID(c); id > 0 {
		taskResponse(c, nil, h.service.Delete(c.Request.Context(), id))
	}
}

func (h *Handler) Cancel(c *gin.Context) {
	if id := taskID(c); id > 0 {
		taskResponse(c, nil, h.service.Cancel(c.Request.Context(), id))
	}
}

func (h *Handler) Retry(c *gin.Context) {
	if id := taskID(c); id > 0 {
		item, err := h.service.Retry(c.Request.Context(), id)
		taskResponse(c, item, err)
	}
}

type createRequest struct {
	ProjectID int64  `json:"project_id"`
	ModelID   int64  `json:"model_id"`
	Prompt    string `json:"prompt"`
	Params    string `json:"params"`
}

const (
	maxReferenceImages = 5
	maxEditImageBytes  = 20 << 20
	maxReferenceBytes  = 40 << 20
)

func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	var input model.TaskInput
	media, _, _ := mime.ParseMediaType(c.ContentType())
	if media == "multipart/form-data" {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReferenceBytes+(6<<20))
		if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
			taskResponse(c, nil, invalid("输入表单无效或文件过大"))
			return
		}
		defer c.Request.MultipartForm.RemoveAll()
		req.ProjectID, _ = strconv.ParseInt(c.PostForm("project_id"), 10, 64)
		req.ModelID, _ = strconv.ParseInt(c.PostForm("model_id"), 10, 64)
		req.Prompt, req.Params = c.PostForm("prompt"), c.PostForm("params")
		var err error
		input, err = readInput(c.Request)
		if err != nil {
			taskResponse(c, nil, err)
			return
		}
	} else {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.InvalidParam)
			return
		}
	}
	if req.ModelID == 0 {
		response.FailWithMessage(c, errcode.InvalidParam, "请选择模型")
		return
	}
	item, err := h.service.Create(c.Request.Context(), req.ProjectID, req.ModelID, req.Prompt, req.Params, input)
	taskResponse(c, item, err)
}

func readInput(req *http.Request) (model.TaskInput, error) {
	files := req.MultipartForm.File["image"]
	if array := req.MultipartForm.File["image[]"]; len(array) > 0 {
		if len(files) > 0 {
			return model.TaskInput{}, invalid("请统一使用 image 或 image[] 上传参考图")
		}
		files = array
	}
	if len(files) == 0 {
		return model.TaskInput{}, invalid("请选择待编辑的图片")
	}
	if len(files) > maxReferenceImages {
		return model.TaskInput{}, invalid("最多可上传 5 张参考图")
	}
	var total int64
	for _, file := range files {
		total += file.Size
	}
	if total > maxReferenceBytes {
		return model.TaskInput{}, invalid("参考图总大小最大 40 MB")
	}
	input, info, err := readEditImagePart(files[0])
	if err != nil {
		return input, err
	}
	for _, file := range files[1:] {
		additional, _, err := readEditImagePart(file)
		if err != nil {
			return model.TaskInput{}, err
		}
		input.AdditionalImages = append(input.AdditionalImages, model.TaskReferenceImage{Data: additional.Image, MIME: additional.MIME})
	}
	mask, _, err := req.FormFile("mask")
	if errors.Is(err, http.ErrMissingFile) {
		return input, nil
	}
	if err != nil {
		return input, invalid("读取蒙版失败")
	}
	defer mask.Close()
	err = readEditMask(&input, info, mask)
	return input, err
}

func readEditImagePart(header *multipart.FileHeader) (model.TaskInput, image.Config, error) {
	file, err := header.Open()
	if err != nil {
		return model.TaskInput{}, image.Config{}, invalid("读取参考图失败")
	}
	defer file.Close()
	return readEditImage(file)
}

func readEditImage(file io.Reader) (model.TaskInput, image.Config, error) {
	data, err := readLimited(file, maxEditImageBytes)
	if err != nil {
		return model.TaskInput{}, image.Config{}, invalid("输入图最大 20 MB")
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return model.TaskInput{}, image.Config{}, invalid("输入图必须是 PNG、JPEG 或 WebP")
	}
	return model.TaskInput{Image: data, MIME: "image/" + format}, info, nil
}

func readEditMask(input *model.TaskInput, info image.Config, mask io.Reader) error {
	data, err := readLimited(mask, (4<<20)-1)
	if err != nil {
		return invalid("蒙版须小于 4 MB")
	}
	maskInfo, maskFormat, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || maskFormat != "png" || maskInfo.Width != info.Width || maskInfo.Height != info.Height {
		return invalid("蒙版必须是与输入图尺寸相同的透明 PNG")
	}
	input.Mask = data
	return nil
}

func taskID(c *gin.Context) int64 {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		response.Fail(c, errcode.InvalidParam)
		return 0
	}
	return id
}

func taskResponse(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		response.Success(c, data)
	case errors.Is(err, ErrModelNotFound):
		response.FailWithMessage(c, errcode.NotFound, "模型不存在")
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Fail(c, errcode.NotFound)
	case errors.Is(err, credit.ErrInsufficientCredits):
		response.Fail(c, errcode.InsufficientCredits)
	case errors.Is(err, ErrInvalidTask):
		response.FailWithMessage(c, errcode.InvalidParam, strings.TrimPrefix(err.Error(), ErrInvalidTask.Error()+": "))
	case errors.Is(err, ErrTaskActive):
		response.FailWithMessage(c, errcode.InvalidParam, "进行中的任务无法删除")
	default:
		response.Fail(c, errcode.Internal)
	}
}
