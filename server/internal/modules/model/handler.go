package modelmodule

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Handler struct{ service *Service }

func (h *Handler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	modelResponse(c, items, err)
}

func (h *Handler) Save(c *gin.Context) {
	id, ok := configurationID(c, true)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var input Input
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	item, err := h.service.Save(c.Request.Context(), id, input)
	modelResponse(c, item, err)
}

func (h *Handler) Delete(c *gin.Context) {
	if id, ok := configurationID(c, false); ok {
		modelResponse(c, nil, h.service.Delete(c.Request.Context(), id))
	}
}

func (h *Handler) SetVisibility(c *gin.Context) {
	id, ok := configurationID(c, false)
	if !ok {
		return
	}
	var input struct {
		Visible *bool `json:"visible"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	if err := c.ShouldBindJSON(&input); err != nil || input.Visible == nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	item, err := h.service.SetVisible(c.Request.Context(), id, *input.Visible)
	modelResponse(c, item, err)
}

func (h *Handler) Reorder(c *gin.Context) {
	ids, ok := reorderIDs(c)
	if !ok {
		return
	}
	modelResponse(c, nil, h.service.Reorder(c.Request.Context(), ids))
}

func (h *Handler) ListProviders(c *gin.Context) {
	items, err := h.service.ListProviders(c.Request.Context())
	modelResponse(c, items, err)
}

func (h *Handler) SaveProvider(c *gin.Context) {
	id, ok := configurationID(c, true)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var input ProviderInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	item, err := h.service.SaveProvider(c.Request.Context(), id, input)
	modelResponse(c, item, err)
}

func (h *Handler) DeleteProvider(c *gin.Context) {
	if id, ok := configurationID(c, false); ok {
		modelResponse(c, nil, h.service.DeleteProvider(c.Request.Context(), id))
	}
}

func (h *Handler) ReorderProviders(c *gin.Context) {
	ids, ok := reorderIDs(c)
	if !ok {
		return
	}
	modelResponse(c, nil, h.service.ReorderProviders(c.Request.Context(), ids))
}

func (h *Handler) SyncProviderModels(c *gin.Context) {
	if id, ok := configurationID(c, false); ok {
		result, err := h.service.SyncProviderModels(c.Request.Context(), id)
		modelResponse(c, result, err)
	}
}

func reorderIDs(c *gin.Context) ([]int64, bool) {
	var input struct {
		IDs []int64 `json:"ids"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, errcode.InvalidParam)
		return nil, false
	}
	return input.IDs, true
}

func configurationID(c *gin.Context, allowCreate bool) (int64, bool) {
	raw := c.Param("id")
	if allowCreate && raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, errcode.InvalidParam)
		return 0, false
	}
	return id, true
}

func modelResponse(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		response.Success(c, data)
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Fail(c, errcode.NotFound)
	case errors.Is(err, ErrBuiltin):
		response.FailWithMessage(c, errcode.InvalidParam, "内置服务商及模型由服务配置管理")
	case errors.Is(err, ErrInUse):
		response.FailWithMessage(c, errcode.InvalidParam, "请先结束或取消相关模型的任务")
	case errors.Is(err, ErrProviderHasModels):
		response.FailWithMessage(c, errcode.InvalidParam, "请先迁移或删除该服务商下的模型")
	case errors.Is(err, ErrCodexSync):
		response.FailWithMessage(c, errcode.Internal, strings.TrimPrefix(err.Error(), ErrCodexSync.Error()+": "))
	case errors.Is(err, ErrInvalid):
		response.FailWithMessage(c, errcode.InvalidParam, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
	default:
		response.Fail(c, errcode.Internal)
	}
}
