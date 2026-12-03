package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultRequestTimeout = 30 * time.Second

var localServiceCandidates = []string{
	"http://127.0.0.1:19723",
	"http://127.0.0.1:19724",
}

type Client struct {
	baseURL string
	http    *http.Client
}

type apiEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type Model struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Provider     string `json:"provider"`
	ProviderName string `json:"provider_name"`
	RemoteModel  string `json:"remote_model"`
	Visible      bool   `json:"visible"`
	Available    bool   `json:"available"`
	SupportsEdit bool   `json:"supports_edit"`
	SupportsGIF  bool   `json:"supports_gif"`
	CreditCost   int64  `json:"credit_cost"`
}

type Project struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	ImageCount  int     `json:"image_count"`
	Covers      []int64 `json:"covers"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type Task struct {
	ID             int64   `json:"id"`
	ProjectID      *int64  `json:"project_id"`
	Type           string  `json:"type"`
	ModelID        int64   `json:"model_id"`
	ModelName      string  `json:"model_name"`
	CreditsCharged *int64  `json:"credits_charged"`
	ImageIDs       []int64 `json:"image_ids"`
	Prompt         string  `json:"prompt"`
	Params         string  `json:"params"`
	Status         string  `json:"status"`
	Progress       int     `json:"progress"`
	Error          string  `json:"error"`
	ImageID        *int64  `json:"image_id"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type ImageInfo struct {
	ID       int64  `json:"id"`
	TaskID   *int64 `json:"task_id"`
	FileName string `json:"file_name"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Format   string `json:"format"`
	Size     int64  `json:"size"`
}

type ImageResult struct {
	ID       int64  `json:"id"`
	Path     string `json:"path"`
	FileName string `json:"file_name"`
	Format   string `json:"format"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Bytes    int64  `json:"bytes"`
}

type createTaskRequest struct {
	ProjectID int64  `json:"project_id"`
	ModelID   int64  `json:"model_id"`
	Prompt    string `json:"prompt"`
	Params    string `json:"params"`
}

func newClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: defaultRequestTimeout},
	}
}

// resolveBaseURL 优先使用显式地址，其次环境变量，最后探测本机正式/开发端口。
func resolveBaseURL(explicit string) (string, error) {
	if value := strings.TrimSpace(explicit); value != "" {
		return normalizeBaseURL(value), nil
	}
	if value := strings.TrimSpace(os.Getenv("IMAGE_STUDIO_API")); value != "" {
		return normalizeBaseURL(value), nil
	}
	for _, candidate := range localServiceCandidates {
		if healthCheck(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("无法连接 Image Studio（已尝试 127.0.0.1:19723 和 19724）。请先启动应用，或用 --api / IMAGE_STUDIO_API 指定地址")
}

func normalizeBaseURL(value string) string {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	return value
}

func healthCheck(baseURL string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/health", nil)
	if err != nil {
		return false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode == http.StatusOK
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, "", out)
}

func (c *Client) postJSON(ctx context.Context, path string, input, out any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, path, bytes.NewReader(body), "application/json", out)
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, contentType string, out any) error {
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("请求 %s 失败: %w", path, err)
	}
	defer response.Body.Close()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	var envelope apiEnvelope
	parseErr := json.Unmarshal(data, &envelope)
	if response.StatusCode >= http.StatusBadRequest {
		if parseErr == nil && envelope.Message != "" {
			return errors.New(envelope.Message)
		}
		return fmt.Errorf("请求失败（HTTP %d）", response.StatusCode)
	}
	if parseErr != nil {
		return fmt.Errorf("服务返回了无法解析的响应（HTTP %d）", response.StatusCode)
	}
	if envelope.Code != 0 {
		if envelope.Message != "" {
			return errors.New(envelope.Message)
		}
		return fmt.Errorf("请求失败（业务码 %d）", envelope.Code)
	}
	if out != nil && len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("解析 %s 响应失败: %w", path, err)
		}
	}
	return nil
}

func (c *Client) listModels(ctx context.Context) ([]Model, error) {
	models := make([]Model, 0)
	err := c.getJSON(ctx, "/api/models", &models)
	return models, err
}

func (c *Client) resolveModel(ctx context.Context, reference string) (Model, error) {
	models, err := c.listModels(ctx)
	if err != nil {
		return Model{}, err
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return Model{}, fmt.Errorf("请用 --model 指定模型，可先运行 models 查看可用模型")
	}
	if id, err := strconv.ParseInt(reference, 10, 64); err == nil {
		for _, item := range models {
			if item.ID == id {
				return usableModel(item)
			}
		}
		return Model{}, fmt.Errorf("模型 ID %d 不存在，运行 models 查看可用模型", id)
	}
	for _, item := range models {
		if item.Name == reference {
			return usableModel(item)
		}
	}
	for _, item := range models {
		if strings.EqualFold(item.Name, reference) {
			return usableModel(item)
		}
	}
	for _, item := range models {
		if strings.EqualFold(item.RemoteModel, reference) {
			return usableModel(item)
		}
	}
	return Model{}, fmt.Errorf("找不到模型 %q，运行 models 查看可用模型", reference)
}

func usableModel(item Model) (Model, error) {
	if !item.Visible {
		return item, fmt.Errorf("模型 %q 未显示，请在模型管理中打开显示", item.Name)
	}
	if !item.Available {
		return item, fmt.Errorf("模型 %q 不可用，请检查服务商地址和凭证", item.Name)
	}
	return item, nil
}

func (c *Client) listProjects(ctx context.Context) ([]Project, error) {
	projects := make([]Project, 0)
	err := c.getJSON(ctx, "/api/projects", &projects)
	return projects, err
}

// findProject 尽量带出项目详情；不在最近项目列表中时仍返回 ID，由服务端校验存在性。
func (c *Client) findProject(ctx context.Context, id int64) (Project, error) {
	projects, err := c.listProjects(ctx)
	if err != nil {
		return Project{}, err
	}
	for _, item := range projects {
		if item.ID == id {
			return item, nil
		}
	}
	return Project{ID: id}, nil
}

// ensureProject 按名称复用已有项目，不存在时创建。用于同对话只保留一个项目分类。
func (c *Client) ensureProject(ctx context.Context, name, description string) (Project, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, false, fmt.Errorf("请用 --name 指定项目名称")
	}
	projects, err := c.listProjects(ctx)
	if err != nil {
		return Project{}, false, err
	}
	for _, item := range projects {
		if strings.EqualFold(strings.TrimSpace(item.Name), name) {
			return item, false, nil
		}
	}
	project, err := c.createProject(ctx, name, description)
	if err != nil {
		return Project{}, false, err
	}
	return project, true, nil
}

func (c *Client) createProject(ctx context.Context, name, description string) (Project, error) {
	var project Project
	body := map[string]string{"name": name, "description": description}
	err := c.postJSON(ctx, "/api/projects", body, &project)
	return project, err
}

func (c *Client) getTask(ctx context.Context, id int64) (Task, error) {
	var task Task
	err := c.getJSON(ctx, fmt.Sprintf("/api/tasks/%d", id), &task)
	return task, err
}

func (c *Client) createTask(ctx context.Context, projectID, modelID int64, prompt, params string, imagePaths []string, maskPath string) (Task, error) {
	var task Task
	if len(imagePaths) == 0 {
		err := c.postJSON(ctx, "/api/tasks", createTaskRequest{
			ProjectID: projectID,
			ModelID:   modelID,
			Prompt:    prompt,
			Params:    params,
		}, &task)
		return task, err
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range map[string]string{
		"project_id": strconv.FormatInt(projectID, 10),
		"model_id":   strconv.FormatInt(modelID, 10),
		"prompt":     prompt,
		"params":     params,
	} {
		if err := writer.WriteField(key, value); err != nil {
			return task, err
		}
	}
	for _, imagePath := range imagePaths {
		if err := addFilePart(writer, "image", imagePath); err != nil {
			return task, err
		}
	}
	if maskPath != "" {
		if err := addFilePart(writer, "mask", maskPath); err != nil {
			return task, err
		}
	}
	if err := writer.Close(); err != nil {
		return task, err
	}
	err := c.do(ctx, http.MethodPost, "/api/tasks", &body, writer.FormDataContentType(), &task)
	return task, err
}

func addFilePart(writer *multipart.Writer, field, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("无法读取 %s: %w", path, err)
	}
	defer file.Close()
	part, err := writer.CreateFormFile(field, filepath.Base(path))
	if err != nil {
		return err
	}
	_, err = io.Copy(part, file)
	return err
}

func (c *Client) waitTask(ctx context.Context, id int64, timeout, interval time.Duration) (Task, error) {
	deadline := time.Now().Add(timeout)
	var latest Task
	for {
		task, err := c.getTask(ctx, id)
		if err != nil {
			return latest, err
		}
		latest = task
		switch task.Status {
		case "succeeded":
			return task, nil
		case "failed", "canceled":
			message := strings.TrimSpace(task.Error)
			if message == "" {
				message = "未返回错误信息"
			}
			return task, &taskFailure{
				Task:   task,
				Reason: fmt.Sprintf("任务 #%d %s：%s", task.ID, taskStatusLabel(task.Status), message),
			}
		}
		if time.Now().After(deadline) {
			return task, fmt.Errorf("等待任务 #%d 超时（%s），可稍后用 `task get %d` 查看", task.ID, timeout, task.ID)
		}
		select {
		case <-ctx.Done():
			return task, ctx.Err()
		case <-time.After(interval):
		}
	}
}

func (c *Client) downloadTaskImages(ctx context.Context, task Task, outDir string) ([]ImageResult, error) {
	images := make([]ImageResult, 0, len(task.ImageIDs))
	for _, id := range task.ImageIDs {
		image, err := c.downloadImage(ctx, id, outDir)
		if err != nil {
			return nil, fmt.Errorf("下载任务 #%d 的图片 #%d 失败: %w", task.ID, id, err)
		}
		images = append(images, image)
	}
	return images, nil
}

func (c *Client) downloadImage(ctx context.Context, id int64, outDir string) (ImageResult, error) {
	var info ImageInfo
	if err := c.getJSON(ctx, fmt.Sprintf("/api/images/%d", id), &info); err != nil {
		return ImageResult{}, err
	}
	if info.ID == 0 {
		info.ID = id
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/images/%d/file", c.baseURL, id), nil)
	if err != nil {
		return ImageResult{}, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return ImageResult{}, err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 8<<10))
		var envelope apiEnvelope
		if json.Unmarshal(data, &envelope) == nil && envelope.Message != "" {
			return ImageResult{}, errors.New(envelope.Message)
		}
		return ImageResult{}, fmt.Errorf("下载图片 #%d 失败（HTTP %d）", id, response.StatusCode)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ImageResult{}, err
	}
	target := uniqueImagePath(outDir, imageFileName(info))
	temp, err := os.CreateTemp(outDir, ".image-studio-*")
	if err != nil {
		return ImageResult{}, err
	}
	tempName := temp.Name()
	written, copyErr := io.Copy(temp, response.Body)
	closeErr := temp.Close()
	if copyErr != nil {
		_ = os.Remove(tempName)
		return ImageResult{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tempName)
		return ImageResult{}, closeErr
	}
	if err := os.Rename(tempName, target); err != nil {
		_ = os.Remove(tempName)
		return ImageResult{}, err
	}
	absolute, err := filepath.Abs(target)
	if err != nil {
		absolute = target
	}
	return ImageResult{
		ID:       info.ID,
		Path:     absolute,
		FileName: filepath.Base(target),
		Format:   info.Format,
		Width:    info.Width,
		Height:   info.Height,
		Bytes:    written,
	}, nil
}

var invalidFileNameChars = strings.NewReplacer(
	"<", "_", ">", "_", ":", "_", `"`, "_", "/", "_", `\`, "_", "|", "_", "?", "_", "*", "_",
)

func imageFileName(info ImageInfo) string {
	name := filepath.Base(strings.TrimSpace(info.FileName))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = fmt.Sprintf("image-%d", info.ID)
	}
	name = invalidFileNameChars.Replace(name)
	if filepath.Ext(name) == "" && info.Format != "" {
		name += "." + strings.TrimPrefix(info.Format, ".")
	}
	return name
}

func uniqueImagePath(dir, name string) string {
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err != nil {
		return target
	}
	extension := filepath.Ext(name)
	base := strings.TrimSuffix(name, extension)
	for index := 2; ; index++ {
		target = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, index, extension))
		if _, err := os.Stat(target); err != nil {
			return target
		}
	}
}

func taskStatusLabel(status string) string {
	switch status {
	case "queued":
		return "排队中"
	case "running":
		return "进行中"
	case "succeeded":
		return "已完成"
	case "failed":
		return "失败"
	case "canceled":
		return "已取消"
	default:
		return status
	}
}
