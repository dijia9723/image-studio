package response

import (
	"github.com/gin-gonic/gin"

	"image-studio/server/internal/shared/errcode"
)

// Body 是统一的接口响应结构。
type Body struct {
	Code    errcode.Code `json:"code"`
	Message string       `json:"message"`
	Data    any          `json:"data"`
}

func Success(c *gin.Context, data any) {
	c.JSON(errcode.OK.HTTPStatus(), Body{Code: errcode.OK, Message: errcode.OK.Message(), Data: data})
}

func Fail(c *gin.Context, code errcode.Code) {
	c.JSON(code.HTTPStatus(), Body{Code: code, Message: code.Message(), Data: nil})
}

func FailWithMessage(c *gin.Context, code errcode.Code, message string) {
	c.JSON(code.HTTPStatus(), Body{Code: code, Message: message, Data: nil})
}
