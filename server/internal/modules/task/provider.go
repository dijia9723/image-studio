package task

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/codex"
	modelmodule "image-studio/server/internal/modules/model"
)

const maxImageBytes = 32 << 20

func upstreamClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			original := via[0]
			if original.Method != http.MethodGet && (req.Method != original.Method || req.URL.Host != original.URL.Host || req.URL.Scheme != original.URL.Scheme) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func (r *Runner) generate(ctx context.Context, taskID int64, mdl model.Model, prompt string, p genParams, input model.TaskInput) ([][]byte, error) {
	if mdl.Provider == modelmodule.Codex {
		var references []codex.ReferenceImage
		for _, image := range input.ReferenceImages() {
			references = append(references, codex.ReferenceImage{Data: image.Data, MIME: image.MIME})
		}
		return r.codex.Generate(ctx, codex.Request{
			Prompt: prompt, Size: p.Size, Count: p.Count, Transparent: p.Background == "transparent",
			References: references,
		})
	}
	endpoint, err := modelmodule.ParseURL(mdl.BaseURL)
	if err != nil {
		return nil, err
	}
	body := make(map[string]any)
	if mdl.Params != "" && json.Unmarshal([]byte(mdl.Params), &body) != nil {
		return nil, errors.New("模型的扩展参数不是有效 JSON")
	}
	if body == nil {
		body = make(map[string]any)
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/")
	endpoint.RawPath = ""

	if mdl.Provider == modelmodule.Gemini {
		if endpoint.Path == "" {
			endpoint.Path = "/v1beta"
		}
		if !strings.HasSuffix(endpoint.Path, ":generateContent") {
			name := strings.TrimPrefix(mdl.RemoteModel, "models/")
			if strings.ContainsAny(name, "/:?%#") {
				return nil, errors.New("Gemini 模型 ID 无效")
			}
			endpoint.Path = path.Join(endpoint.Path, "models", name) + ":generateContent"
		}
		applyGeminiSize(body, p.Size)
		return r.generateGemini(ctx, taskID, endpoint.String(), mdl.APIKey, body, prompt, input)
	}

	if mdl.Provider == modelmodule.DashScope {
		return r.generateDashScope(ctx, taskID, dashScopeEndpoint(endpoint), mdl.APIKey, mdl.RemoteModel, body, prompt, p, input)
	}

	imageRoute := strings.HasSuffix(endpoint.Path, "/images/generations") || strings.HasSuffix(endpoint.Path, "/images/edits")
	if imageRoute {
		endpoint.Path = path.Dir(path.Dir(endpoint.Path))
	}
	if endpoint.Path == "" && !imageRoute {
		endpoint.Path = "/v1"
	}
	operation := "generations"
	if len(input.Image) > 0 {
		operation = "edits"
	}
	endpoint.Path = path.Join(endpoint.Path, "images", operation)

	for _, field := range []string{"model", "prompt", "n", "image", "image[]", "mask", "stream", "partial_images", "frame_count", "frame_duration_ms"} {
		delete(body, field)
	}
	body["model"], body["prompt"], body["n"] = mdl.RemoteModel, prompt, p.Count
	for key, value := range map[string]string{"size": p.Size, "quality": p.Quality, "background": p.Background, "moderation": p.Moderation, "complexity": p.Complexity, "output_format": p.Format} {
		if value != "" {
			body[key] = value
		}
	}
	if mdl.Provider == modelmodule.GPTImage {
		delete(body, "response_format")
		if p.Format == "base64" {
			delete(body, "output_format")
		}
	}
	if p.Format == "gif" {
		delete(body, "output_compression")
		body["frame_count"], body["frame_duration_ms"] = p.FrameCount, p.FrameDuration
	} else if p.Compression != nil {
		body["output_compression"] = *p.Compression
	}
	if specified, _ := body["output_format"].(string); specified == "gif" && !mdl.SupportsGIF {
		return nil, errors.New("请在模型配置中启用 GIF")
	}

	send := func() ([]byte, error) {
		data, contentType, err := encodeImageRequest(body, input, mdl.JSONImageEdits)
		if err != nil {
			return nil, err
		}
		return r.post(ctx, taskID, endpoint.String(), "Authorization", bearer(mdl.APIKey), contentType, data)
	}
	response, err := send()
	if err != nil && ctx.Err() == nil && operation == "edits" && mdl.RemoteModel == "seedream-5.0-lite-x" && seedreamEditFallback(body, err) {
		response, err = send()
	}
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		}
	}
	if err := json.Unmarshal(response, &parsed); err != nil {
		return nil, errors.New("上游未返回有效的图片响应")
	}
	if len(parsed.Data) < p.Count {
		return nil, fmt.Errorf("上游返回 %d 张图片，任务请求了 %d 张", len(parsed.Data), p.Count)
	}
	limit := min(len(parsed.Data), maxGenerationImages)
	images := make([][]byte, 0, limit)
	for _, item := range parsed.Data[:limit] {
		var data []byte
		var err error
		switch {
		case item.B64JSON != "":
			data, err = base64.StdEncoding.DecodeString(item.B64JSON)
		case item.URL != "":
			data, err = r.download(ctx, resolveURL(endpoint, item.URL), mdl.APIKey, endpoint.Host)
		default:
			err = errors.New("图片结果缺少 Base64 数据或下载地址")
		}
		if err != nil {
			return nil, err
		}
		images = append(images, data)
	}
	return images, nil
}

// Retry only if the gateway rejected a field we can fall back to a default for.
func seedreamEditFallback(body map[string]any, err error) bool {
	var failure *upstreamHTTPError
	if !errors.As(err, &failure) || failure.status != http.StatusBadRequest || failure.code != "invalid_parameter" {
		return false
	}
	fields := make([]string, 0, 4)
	if _, ok := body["size"]; ok {
		fields = append(fields, "size")
	}
	for _, field := range []string{"quality", "background", "moderation"} {
		if body[field] == "auto" {
			fields = append(fields, field)
		}
	}
	if failure.param != "" {
		if !slices.Contains(fields, failure.param) {
			return false
		}
		delete(body, failure.param)
		return true
	}
	for _, field := range fields {
		delete(body, field)
	}
	return len(fields) > 0
}

func encodeImageRequest(body map[string]any, input model.TaskInput, jsonEdits bool) ([]byte, string, error) {
	images := input.ReferenceImages()
	if len(images) == 0 || jsonEdits {
		if len(images) > 0 {
			// Codex-compatible gateways accept edit images and masks as JSON references.
			refs := make([]map[string]string, 0, len(images))
			for _, image := range images {
				refs = append(refs, map[string]string{"image_url": imageDataURL(image.MIME, image.Data)})
			}
			body["images"] = refs
			if len(input.Mask) != 0 {
				body["mask"] = map[string]string{"image_url": imageDataURL("image/png", input.Mask)}
			}
		}
		data, err := json.Marshal(body)
		return data, "application/json", err
	}
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	for key, value := range body {
		field, ok := value.(string)
		if !ok {
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, "", err
			}
			field = string(encoded)
		}
		if err := writer.WriteField(key, field); err != nil {
			return nil, "", err
		}
	}
	imageField := "image"
	if len(images) > 1 {
		imageField = "image[]"
	}
	for _, image := range images {
		if err := writeImagePart(writer, imageField, image.MIME, image.Data); err != nil {
			return nil, "", err
		}
	}
	if len(input.Mask) > 0 {
		if err := writeImagePart(writer, "mask", "image/png", input.Mask); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return buffer.Bytes(), writer.FormDataContentType(), nil
}

func imageDataURL(mimeType string, data []byte) string {
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func writeImagePart(writer *multipart.Writer, field, mimeType string, data []byte) error {
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name=%q; filename=%q`, field, field+"."+strings.TrimPrefix(mimeType, "image/"))},
		"Content-Type":        {mimeType},
	})
	if err != nil {
		return err
	}
	_, err = part.Write(data)
	return err
}

func (r *Runner) generateGemini(ctx context.Context, taskID int64, endpoint, key string, body map[string]any, prompt string, input model.TaskInput) ([][]byte, error) {
	parts := []map[string]any{{"text": prompt}}
	for _, image := range input.ReferenceImages() {
		parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": image.MIME, "data": image.Data}})
	}
	body["contents"] = []map[string]any{{"role": "user", "parts": parts}}
	settings, _ := body["generationConfig"].(map[string]any)
	if settings == nil {
		settings = make(map[string]any)
	}
	settings["responseModalities"] = []string{"TEXT", "IMAGE"}
	body["generationConfig"] = settings
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	data, err := r.post(ctx, taskID, endpoint, "x-goog-api-key", key, "application/json", payload)
	if err != nil {
		return nil, err
	}
	var result struct {
		Candidates []struct {
			FinishReason string
			Content      struct {
				Parts []struct {
					InlineData struct {
						Data     []byte
						MIMEType string
					}
					Thought bool
				}
			}
		}
		PromptFeedback struct{ BlockReason string }
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, errors.New("Gemini 未返回有效响应")
	}
	for _, candidate := range result.Candidates {
		for _, part := range candidate.Content.Parts {
			if !part.Thought && strings.HasPrefix(part.InlineData.MIMEType, "image/") && len(part.InlineData.Data) > 0 {
				return [][]byte{part.InlineData.Data}, nil
			}
		}
	}
	reason := result.PromptFeedback.BlockReason
	if reason == "" && len(result.Candidates) > 0 {
		reason = result.Candidates[0].FinishReason
	}
	if reason != "" {
		return nil, fmt.Errorf("Gemini 未返回图片（%s）", reason)
	}
	return nil, errors.New("Gemini 未返回图片")
}

func applyGeminiSize(body map[string]any, size string) {
	if size == "" || size == "auto" {
		return
	}
	parts := imageSize.FindStringSubmatch(size)
	if parts == nil {
		return
	}
	width, _ := strconv.Atoi(parts[1])
	height, _ := strconv.Atoi(parts[2])
	settings, _ := body["generationConfig"].(map[string]any)
	if settings == nil {
		settings = make(map[string]any)
	}
	imageConfig, _ := settings["imageConfig"].(map[string]any)
	if imageConfig == nil {
		imageConfig = make(map[string]any)
	}
	imageConfig["aspectRatio"] = fmt.Sprintf("%d:%d", width/gcd(width, height), height/gcd(width, height))
	if tier := resolutionTier(width, height); tier != "" {
		imageConfig["imageSize"] = tier
	} else {
		delete(imageConfig, "imageSize")
	}
	settings["imageConfig"] = imageConfig
	body["generationConfig"] = settings
}

func resolutionTier(width, height int) string {
	side := max(width, height)
	switch {
	case side >= 4096:
		return "4K"
	case side >= 2048:
		return "2K"
	default:
		return ""
	}
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// dashScopeEndpoint 把 Base URL 归一化为 DashScope 原生同步生图接口。
func dashScopeEndpoint(endpoint *url.URL) string {
	const route = "/api/v1/services/aigc/multimodal-generation/generation"
	normalized := *endpoint
	base := strings.TrimRight(endpoint.Path, "/")
	switch {
	case strings.HasSuffix(base, "/multimodal-generation/generation"):
		normalized.Path = base
	case strings.HasSuffix(base, "/compatible-mode/v1"):
		normalized.Path = strings.TrimSuffix(base, "/compatible-mode/v1") + route
	case strings.HasSuffix(base, "/api/v1"):
		normalized.Path = base + "/services/aigc/multimodal-generation/generation"
	default:
		normalized.Path = base + route
	}
	normalized.RawPath = ""
	return normalized.String()
}

// generateDashScope 调用 DashScope 原生多模态接口，生图和编辑共用同一路由。
func (r *Runner) generateDashScope(ctx context.Context, taskID int64, endpoint, key, remoteModel string,
	extras map[string]any, prompt string, p genParams, input model.TaskInput) ([][]byte, error) {
	references := input.ReferenceImages()
	content := make([]map[string]any, 0, len(references)+1)
	for _, image := range references {
		content = append(content, map[string]any{"image": imageDataURL(image.MIME, image.Data)})
	}
	content = append(content, map[string]any{"text": prompt})
	parameters := make(map[string]any, len(extras)+2)
	for name, value := range extras {
		parameters[name] = value
	}
	parameters["n"] = p.Count
	if p.Size != "" && p.Size != "auto" {
		parameters["size"] = strings.ReplaceAll(p.Size, "x", "*")
	} else {
		delete(parameters, "size")
	}
	body := map[string]any{
		"model": remoteModel,
		"input": map[string]any{
			"messages": []map[string]any{{"role": "user", "content": content}},
		},
		"parameters": parameters,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, errors.New("无法构造上游请求")
	}
	response, err := r.post(ctx, taskID, endpoint, "Authorization", bearer(key), "application/json", payload)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Output struct {
			Choices []struct {
				Message struct {
					Content []struct {
						Image string `json:"image"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"output"`
	}
	if err := json.Unmarshal(response, &parsed); err != nil {
		return nil, errors.New("上游未返回有效的图片响应")
	}
	base, _ := url.Parse(endpoint)
	images := make([][]byte, 0, p.Count)
	for _, choice := range parsed.Output.Choices {
		for _, item := range choice.Message.Content {
			if item.Image == "" {
				continue
			}
			data, err := r.download(ctx, resolveURL(base, item.Image), key, base.Host)
			if err != nil {
				return nil, err
			}
			images = append(images, data)
			if len(images) == maxGenerationImages {
				return images, nil
			}
		}
	}
	if len(images) < p.Count {
		return nil, fmt.Errorf("上游返回 %d 张图片，任务请求了 %d 张", len(images), p.Count)
	}
	return images, nil
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func bearer(key string) string {
	if key == "" {
		return ""
	}
	return "Bearer " + key
}

type upstreamHTTPError struct {
	status  int
	message string
	code    string
	param   string
}

func (e *upstreamHTTPError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("上游 HTTP %d %s", e.status, e.message))
}

func (r *Runner) post(ctx context.Context, taskID int64, endpoint, authHeader, auth, contentType string, data []byte) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("无法构造上游请求")
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "application/json")
	if auth != "" {
		request.Header.Set(authHeader, auth)
	} else {
		authHeader = ""
	}
	secret := strings.TrimPrefix(auth, "Bearer ")
	recorded := taskID > 0 && r.recordRequest(ctx, taskID, endpoint, authHeader, contentType, data, secret)
	response, err := r.client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return nil, fmt.Errorf("上游响应超时（%s），请稍后重试或缩短生成参数", r.timeout)
		}
		msg := err.Error()
		if auth != "" {
			msg = strings.ReplaceAll(msg, strings.TrimPrefix(auth, "Bearer "), "[已隐藏]")
		}
		if len(msg) > 240 {
			msg = msg[:240]
		}
		return nil, fmt.Errorf("连接上游失败：%s，请检查 Base URL 与网络", msg)
	}
	defer response.Body.Close()
	var responseBody []byte
	if recorded {
		defer func() {
			r.recordResponse(ctx, taskID, response, responseBody, secret)
		}()
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		responseBody, _ = io.ReadAll(io.LimitReader(response.Body, 64<<10))
		var failure struct {
			Error   struct{ Message, Code, Param string } `json:"error"`
			Message string                                `json:"message"`
		}
		_ = json.NewDecoder(bytes.NewReader(responseBody)).Decode(&failure)
		msg := failure.Error.Message
		if msg == "" {
			msg = failure.Message
		}
		if auth != "" {
			msg = strings.ReplaceAll(msg, strings.TrimPrefix(auth, "Bearer "), "[已隐藏]")
		}
		return nil, &upstreamHTTPError{status: response.StatusCode, message: msg, code: failure.Error.Code, param: failure.Error.Param}
	}
	responseBody, err = readLimited(response.Body, 4*maxImageBytes*4/3+(1<<20))
	return responseBody, err
}

// resolveURL 把上游返回的相对地址（如 /v1/media/x.webp）补齐为完整地址。
func resolveURL(base *url.URL, raw string) string {
	reference, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	return base.ResolveReference(reference).String()
}

func (r *Runner) download(ctx context.Context, rawURL, apiKey, apiHost string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil || (request.URL.Scheme != "https" && request.URL.Scheme != "http") || request.URL.User != nil {
		return nil, errors.New("上游返回了无效的图片下载地址")
	}
	// 相对地址来自服务商自身域名，按需携带凭证；外部 CDN 则不带。
	if apiKey != "" && request.URL.Host == apiHost {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	response, err := r.client.Do(request)
	if err != nil {
		return nil, errors.New("下载上游图片失败")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载图片失败，HTTP %d", response.StatusCode)
	}
	return readLimited(response.Body, maxImageBytes)
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if int64(len(data)) > maxBytes {
		return nil, errors.New("上游文件超过工作台大小限制")
	}
	return data, err
}
