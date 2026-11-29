package project

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Handler struct {
	service *Service
}

func (h *Handler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, items)
}

type createRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	item, err := h.service.Create(c.Request.Context(), req.Name, req.Description)
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, item)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	switch err := h.service.Delete(c.Request.Context(), id); {
	case errors.Is(err, gorm.ErrRecordNotFound):
		response.Fail(c, errcode.NotFound)
	case errors.Is(err, ErrLastProject):
		response.FailWithMessage(c, errcode.InvalidParam, "至少保留一个项目")
	case err != nil:
		response.Fail(c, errcode.Internal)
	default:
		response.Success(c, nil)
	}
}

type addImageRequest struct {
	ImageID int64 `json:"image_id"`
}

func (h *Handler) AddImage(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	var req addImageRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ImageID == 0 {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	switch err := h.service.AddImage(c.Request.Context(), id, req.ImageID); {
	case errors.Is(err, ErrProjectNotFound), errors.Is(err, ErrImageNotFound):
		response.Fail(c, errcode.NotFound)
	case err != nil:
		response.Fail(c, errcode.Internal)
	default:
		response.Success(c, nil)
	}
}

func (h *Handler) RemoveImage(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	imageID, err := strconv.ParseInt(c.Param("image_id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	if err := h.service.RemoveImage(c.Request.Context(), id, imageID); err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) Images(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	var before int64
	if raw := c.Query("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			response.Fail(c, errcode.InvalidParam)
			return
		}
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.service.Images(c.Request.Context(), id, before, limit)
	if errors.Is(err, ErrProjectNotFound) {
		response.Fail(c, errcode.NotFound)
		return
	}
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, items)
}
