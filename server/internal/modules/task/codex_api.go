package task

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/codex"
	modelmodule "image-studio/server/internal/modules/model"
)

func (r *Runner) RegisterCodexAPI(group *gin.RouterGroup) {
	group.Use(requireLocalClient)
	group.GET("/models", func(c *gin.Context) {
		models, err := r.models.VisibleCodexImageModels(c.Request.Context())
		if err != nil {
			codexAPIError(c, http.StatusInternalServerError, "server_error", "无法读取本地服务配置")
			return
		}
		data := make([]gin.H, 0, len(models))
		seen := make(map[string]bool, len(models))
		for _, model := range models {
			if !seen[model.RemoteModel] {
				data = append(data, gin.H{"id": model.RemoteModel, "object": "model", "created": 0, "owned_by": "local"})
				seen[model.RemoteModel] = true
			}
		}
		c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
	})
	group.POST("/images/generations", r.codexImageGeneration)
}

func requireLocalClient(c *gin.Context) {
	peer, _, _ := net.SplitHostPort(c.Request.RemoteAddr)
	host := c.Request.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if !net.ParseIP(peer).IsLoopback() || !config.IsLoopbackHost(strings.Trim(host, "[]")) {
		codexAPIError(c, http.StatusForbidden, "invalid_request_error", "本地 Codex 接口仅接受本机请求")
		return
	}
	if origin := c.GetHeader("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !config.IsLoopbackHost(u.Hostname()) {
			codexAPIError(c, http.StatusForbidden, "invalid_request_error", "本地 Codex 接口仅接受本机来源")
			return
		}
	}
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func (r *Runner) codexImageGeneration(c *gin.Context) {
	ctx := c.Request.Context()
	models, err := r.models.VisibleCodexImageModels(ctx)
	if err != nil {
		codexAPIError(c, http.StatusInternalServerError, "server_error", "无法读取本地服务配置")
		return
	}
	if len(models) == 0 {
		codexAPIError(c, http.StatusNotFound, "invalid_request_error", "请先在模型管理添加并显示本地 Codex 生图模型")
		return
	}
	var input struct {
		Model          string `json:"model"`
		Prompt         string `json:"prompt"`
		Count          *int   `json:"n"`
		Size           string `json:"size"`
		Background     string `json:"background"`
		OutputFormat   string `json:"output_format"`
		ResponseFormat string `json:"response_format"`
		Quality        string `json:"quality"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		codexAPIError(c, http.StatusBadRequest, "invalid_request_error", "生图请求包含无效 JSON 或不支持的字段")
		return
	}
	input.Model = codex.CanonicalImageModelID(input.Model)
	index := slices.IndexFunc(models, func(item model.Model) bool {
		return item.RemoteModel == input.Model
	})
	if index == -1 {
		codexAPIError(c, http.StatusNotFound, "invalid_request_error", "请使用 /v1/models 中的本地 GPT Image 模型 ID")
		return
	}
	mdl := models[index]
	if !mdl.Available && mdl.Provider == modelmodule.GPTImage {
		codexAPIError(c, http.StatusServiceUnavailable, "server_error", "请检查本地 Codex 服务商的 GPT Image API 地址和凭证")
		return
	}
	if mdl.Provider == modelmodule.Codex && mdl.RemoteModel != codex.ModelID {
		codexAPIError(c, http.StatusUnprocessableEntity, "invalid_request_error", "请在本地 Codex 服务商配置支持该型号的 GPT Image API")
		return
	}
	prompt := strings.TrimSpace(input.Prompt)
	if prompt == "" {
		codexAPIError(c, http.StatusBadRequest, "invalid_request_error", "请提供非空 prompt")
		return
	}
	if input.ResponseFormat != "" && input.ResponseFormat != "b64_json" {
		codexAPIError(c, http.StatusBadRequest, "invalid_request_error", "response_format 支持 b64_json")
		return
	}
	if input.OutputFormat != "" && input.OutputFormat != "png" {
		codexAPIError(c, http.StatusBadRequest, "invalid_request_error", "output_format 支持 png")
		return
	}
	count := 1
	if input.Count != nil {
		count = *input.Count
		if count < 1 || count > maxGenerationImages {
			codexAPIError(c, http.StatusBadRequest, "invalid_request_error", "n 请填写 1 到 4")
			return
		}
	}
	params, err := validateParams(genParams{
		Count: count, Size: input.Size, Background: input.Background, Format: input.OutputFormat, Quality: input.Quality,
	}, mdl, model.TaskInput{})
	if err != nil {
		codexAPIError(c, http.StatusBadRequest, "invalid_request_error", strings.TrimPrefix(err.Error(), ErrInvalidTask.Error()+": "))
		return
	}
	images, err := r.generate(ctx, 0, mdl, prompt, params, model.TaskInput{})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, codex.ErrMissing) {
			status = http.StatusServiceUnavailable
		}
		codexAPIError(c, status, "server_error", err.Error())
		return
	}
	data := make([]struct {
		Image []byte `json:"b64_json"`
	}, len(images))
	for i, image := range images {
		data[i].Image = image
	}
	c.JSON(http.StatusOK, gin.H{"created": time.Now().Unix(), "data": data})
}

func codexAPIError(c *gin.Context, status int, kind, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"message": message, "type": kind}})
}
