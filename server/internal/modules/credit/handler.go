package credit

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"image-studio/server/internal/shared/errcode"
	"image-studio/server/internal/shared/response"
)

type Handler struct {
	service *Service
}

func (h *Handler) Balance(c *gin.Context) {
	account, err := h.service.Balance(c.Request.Context())
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, account)
}

func (h *Handler) Logs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	logs, err := h.service.Logs(c.Request.Context(), limit)
	if err != nil {
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, logs)
}

type redeemRequest struct {
	Code string `json:"code"`
}

func (h *Handler) Redeem(c *gin.Context) {
	var req redeemRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Code == "" {
		response.Fail(c, errcode.InvalidParam)
		return
	}
	account, err := h.service.Redeem(c.Request.Context(), req.Code)
	if errors.Is(err, ErrInvalidRedeemCode) {
		response.Fail(c, errcode.RedeemCodeInvalid)
		return
	}
	if err != nil {
		c.Error(err)
		response.Fail(c, errcode.Internal)
		return
	}
	response.Success(c, account)
}
