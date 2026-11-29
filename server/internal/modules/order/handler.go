package order

import (
	"github.com/gin-gonic/gin"
	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Handler struct{ service *Service }

func (h *Handler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, items)
}
