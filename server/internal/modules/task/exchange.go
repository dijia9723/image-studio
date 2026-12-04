package task

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"image-studio/server/internal/model"
)

const exchangePreviewLimit = 256 << 10
const inlineRequestLimit = 4 << 10

type exchangeDetails struct {
	model.TaskExchange
	InlineBody   string `json:"inline_body,omitempty"`
	BodyFilename string `json:"body_filename"`
}

func (h *Handler) Exchange(c *gin.Context) {
	id := taskID(c)
	if id == 0 {
		return
	}
	var details exchangeDetails
	db := h.service.db.WithContext(c.Request.Context())
	err := db.Model(&model.TaskExchange{}).
		Select(`task_id, url, auth_header, request_content_type, request_preview, response_status, response_content_type, response_preview,
		CASE WHEN request_content_type = 'application/json' AND length(request_body) <= ? THEN CAST(request_body AS TEXT) ELSE '' END AS inline_body`, inlineRequestLimit).
		First(&details, "task_id = ?", id).Error
	c.Header("Cache-Control", "no-store")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = db.Select("id").First(&model.Task{}, id).Error
		taskResponse(c, nil, err)
		return
	}
	details.BodyFilename = requestBodyFilename(id, details.RequestContentType)
	taskResponse(c, details, err)
}

func (h *Handler) ExchangeRequestBody(c *gin.Context) {
	id := taskID(c)
	if id == 0 {
		return
	}
	var exchange model.TaskExchange
	err := h.service.db.WithContext(c.Request.Context()).Select("request_body", "request_content_type").
		First(&exchange, "task_id = ?", id).Error
	if err != nil {
		taskResponse(c, nil, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": requestBodyFilename(id, exchange.RequestContentType)}))
	c.Data(http.StatusOK, "application/octet-stream", exchange.RequestBody)
}

func requestBodyFilename(taskID int64, contentType string) string {
	extension := "body"
	if contentType == "application/json" {
		extension = "json"
	}
	return fmt.Sprintf("task-%d-request.%s", taskID, extension)
}

func (r *Runner) recordRequest(ctx context.Context, taskID int64, endpoint, authHeader, contentType string, body []byte, secret string) bool {
	exchange := model.TaskExchange{
		TaskID: taskID, URL: endpoint, AuthHeader: authHeader, RequestContentType: contentType,
		RequestBody: body, RequestPreview: exchangePreview(body, contentType, secret),
	}
	// One exchange per task: a compatibility retry replaces the previous attempt.
	if err := r.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&exchange).Error; err != nil {
		r.logger.Warn("无法保存任务请求", "task_id", taskID, "error", err)
		return false
	}
	return true
}

func (r *Runner) recordResponse(ctx context.Context, taskID int64, resp *http.Response, body []byte, secret string) {
	contentType := resp.Header.Get("Content-Type")
	preview := exchangePreview(body, contentType, secret)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := r.db.WithContext(ctx).Model(&model.TaskExchange{}).Where("task_id = ?", taskID).Updates(map[string]any{
		"response_status": resp.StatusCode, "response_content_type": hideExchangeSecret(contentType, secret), "response_preview": preview,
	}).Error
	if err != nil {
		r.logger.Warn("无法保存任务响应", "task_id", taskID, "error", err)
	}
}

func exchangePreview(body []byte, contentType, secret string) string {
	if len(body) == 0 {
		return ""
	}
	mediaType, params, _ := mime.ParseMediaType(contentType)
	if mediaType == "multipart/form-data" {
		return multipartPreview(body, params["boundary"], secret)
	}
	if strings.HasPrefix(mediaType, "image/") {
		return fmt.Sprintf("[%s 图片数据，%d 字节]", mediaType, len(body))
	}
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		var value any
		decoder := json.NewDecoder(bytes.NewReader(trimmed))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err == nil && decoder.InputOffset() == int64(len(trimmed)) {
			return formatExchangePreview(redactExchangeValue(value, false, secret))
		}
	}
	return clipExchangePreview(hideExchangeSecret(string(body), secret))
}

func multipartPreview(body []byte, boundary, secret string) string {
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	type field struct {
		Name        string  `json:"name"`
		Value       *string `json:"value,omitempty"`
		Filename    string  `json:"filename,omitempty"`
		ContentType string  `json:"content_type,omitempty"`
		Bytes       int64   `json:"bytes,omitempty"`
	}
	var fields []field
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return formatExchangePreview(fields)
		}
		if err != nil {
			return "无法解析 multipart 请求预览"
		}
		item := field{Name: part.FormName(), Filename: part.FileName()}
		if item.Filename == "" {
			value, _ := io.ReadAll(part)
			text := hideExchangeSecret(string(value), secret)
			item.Value = &text
		} else {
			item.ContentType = part.Header.Get("Content-Type")
			item.Bytes, _ = io.Copy(io.Discard, part)
		}
		fields = append(fields, item)
	}
}

func redactExchangeValue(value any, inlineImage bool, secret string) any {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			switch {
			case key == "b64_json" || (inlineImage && key == "data"):
				item[key] = "[图片 Base64 已省略]"
			default:
				item[key] = redactExchangeValue(child, key == "inlineData" || key == "inline_data", secret)
			}
		}
	case []any:
		for i, child := range item {
			item[i] = redactExchangeValue(child, false, secret)
		}
	case string:
		if strings.HasPrefix(item, "data:image/") && strings.Contains(item, ";base64,") {
			return "[图片 Base64 已省略]"
		}
		return hideExchangeSecret(item, secret)
	}
	return value
}

func hideExchangeSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[已隐藏]")
}

func formatExchangePreview(value any) string {
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return ""
	}
	return clipExchangePreview(string(body))
}

func clipExchangePreview(text string) string {
	if len(text) <= exchangePreviewLimit {
		return strings.ToValidUTF8(text, "�")
	}
	return strings.ToValidUTF8(text[:exchangePreviewLimit], "") + "\n[预览已截断]"
}
