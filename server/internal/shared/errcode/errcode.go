package errcode

import "net/http"

// Code 是业务错误码，提示语统一使用中文。
type Code int

const (
	OK                  Code = 0
	InvalidParam        Code = 10001
	NotFound            Code = 10002
	InsufficientCredits Code = 20001
	RedeemCodeInvalid   Code = 20002
	TranslateFailed     Code = 30001
	Internal            Code = 50000
)

var messages = map[Code]string{
	OK:                  "成功",
	InvalidParam:        "参数不合法",
	NotFound:            "资源不存在",
	InsufficientCredits: "积分不足，请先购买",
	RedeemCodeInvalid:   "兑换码无效或已被使用",
	TranslateFailed:     "在线翻译暂时不可用，请稍后重试",
	Internal:            "服务器内部错误",
}

func (c Code) Message() string {
	if message, ok := messages[c]; ok {
		return message
	}
	return "未知错误"
}

func (c Code) HTTPStatus() int {
	switch c {
	case OK:
		return http.StatusOK
	case InvalidParam:
		return http.StatusBadRequest
	case NotFound:
		return http.StatusNotFound
	case InsufficientCredits, RedeemCodeInvalid:
		return http.StatusBadRequest
	case TranslateFailed:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
