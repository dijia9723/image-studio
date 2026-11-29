package translate

import (
	"errors"

	"github.com/gin-gonic/gin"

	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Handler struct {
	service *Service
}

type request struct {
	Text string `json:"text"`
	From string `json:"from"`
	To   string `json:"to"`
}

func (h *Handler) Translate(c *gin.Context) {
	var req request
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	text, err := h.service.Translate(c.Request.Context(), req.Text, req.From, req.To)
	if errors.Is(err, ErrInvalidText) {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	if err != nil {
		c.Error(err)
		response.Fail(c, errcode.TranslateFailed)
		return
	}
	response.Success(c, gin.H{"text": text})
}
