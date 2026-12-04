package task

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"image-studio/server/internal/model"
	modelmodule "image-studio/server/internal/modules/model"
)

type genParams struct {
	Size          string `json:"size,omitempty"`
	Quality       string `json:"quality,omitempty"`
	Count         int    `json:"count"`
	Background    string `json:"background,omitempty"`
	Format        string `json:"format,omitempty"`
	Compression   *int   `json:"compression,omitempty"`
	Moderation    string `json:"moderation,omitempty"`
	Complexity    string `json:"complexity,omitempty"`
	FrameCount    int    `json:"frame_count,omitempty"`
	FrameDuration int    `json:"frame_duration_ms,omitempty"`
}

const maxGenerationImages = 4

var imageSize = regexp.MustCompile(`^([1-9][0-9]{0,4})x([1-9][0-9]{0,4})$`)

func parseParams(raw string, mdl model.Model, input model.TaskInput) (genParams, error) {
	p := genParams{}
	if raw != "" && (strings.TrimSpace(raw) == "null" || json.Unmarshal([]byte(raw), &p) != nil) {
		return p, invalid("生成参数必须是 JSON 对象")
	}
	return validateParams(p, mdl, input)
}

func validateParams(p genParams, mdl model.Model, input model.TaskInput) (genParams, error) {
	p.Size = strings.ReplaceAll(option(p.Size, map[string]string{"自动": "auto"}), "×", "x")
	if p.Size != "" && p.Size != "auto" && !imageSize.MatchString(p.Size) {
		return p, invalid("尺寸请填写 WIDTHxHEIGHT 或 auto")
	}
	p.Quality = option(p.Quality, map[string]string{"自动": "auto", "低": "low", "中": "medium", "高": "high"})
	p.Background = option(p.Background, map[string]string{"自动": "auto", "透明": "transparent", "不透明": "opaque"})
	p.Moderation = option(p.Moderation, map[string]string{"自动": "auto", "宽松": "low"})
	p.Format = option(p.Format, map[string]string{"jpg": "jpeg"})
	if p.Count == 0 {
		p.Count = 1
	}
	if p.Count < 1 || p.Count > maxGenerationImages || (mdl.Provider == modelmodule.Gemini && p.Count != 1) {
		return p, invalid("生成数量超出模型支持范围")
	}
	if len(input.Image) != 0 && !mdl.SupportsEdit {
		return p, invalid("当前模型未启用图片编辑")
	}
	if mdl.Provider == modelmodule.Codex {
		if len(input.Mask) != 0 {
			return p, invalid("Codex 编辑请用提示词描述修改区域")
		}
		if p.Format != "" && p.Format != "png" && p.Format != "base64" {
			return p, invalid("Codex 生图支持 PNG 输出")
		}
		if (p.Quality != "" && p.Quality != "auto") || (p.Moderation != "" && p.Moderation != "auto") ||
			p.Complexity != "" || p.Compression != nil || p.FrameCount != 0 || p.FrameDuration != 0 {
			return p, invalid("Codex 生图支持尺寸提示、背景和 PNG 输出")
		}
		if p.Background != "" && p.Background != "auto" && p.Background != "opaque" && p.Background != "transparent" {
			return p, invalid("Codex 生图的背景请使用 auto、opaque 或 transparent")
		}
	}
	if mdl.Provider == modelmodule.DashScope {
		if len(input.Mask) != 0 {
			return p, invalid("DashScope 原生接口不支持蒙版，请用提示词描述修改区域")
		}
		if p.Size != "" && p.Size != "auto" {
			parts := imageSize.FindStringSubmatch(p.Size)
			width, _ := strconv.Atoi(parts[1])
			height, _ := strconv.Atoi(parts[2])
			if area := width * height; area < 262144 || area > 6553600 {
				return p, invalid(fmt.Sprintf("DashScope 图片面积需在 262144–6553600 像素之间（约 512×512 至 2560×2560），当前 %dx%d 为 %d 像素", width, height, area))
			}
		}
	}
	switch p.Format {
	case "gif":
		if !mdl.SupportsGIF {
			return p, invalid("当前模型未启用 GIF 输出")
		}
		if len(input.Mask) > 0 || p.Compression != nil || p.Background == "transparent" {
			return p, invalid("GIF 请使用自动或不透明背景，并移除蒙版与压缩设置")
		}
		if p.Size != "" && p.Size != "auto" {
			parts := imageSize.FindStringSubmatch(p.Size)
			w, _ := strconv.Atoi(parts[1])
			h, _ := strconv.Atoi(parts[2])
			if w%16 != 0 || h%16 != 0 {
				return p, invalid("GIF 的宽和高必须是 16 的倍数")
			}
		}
		if p.FrameCount == 0 {
			p.FrameCount = 9
		}
		if p.FrameDuration == 0 {
			p.FrameDuration = 200
		}
		if p.FrameCount < 2 || p.FrameCount > 16 || p.FrameDuration < 20 || p.FrameDuration > 2000 {
			return p, invalid("GIF 支持 2–16 帧，每帧 20–2000 毫秒")
		}
	case "", "png", "jpeg", "webp":
		if p.Background == "transparent" && p.Format == "jpeg" {
			return p, invalid("透明背景请使用 PNG 或 WebP")
		}
		if p.Format != "jpeg" && p.Format != "webp" {
			p.Compression = nil
		}
		if p.Compression != nil && (*p.Compression < 0 || *p.Compression > 100) {
			return p, invalid("输出压缩范围为 0–100")
		}
		p.FrameCount, p.FrameDuration = 0, 0
	case "base64":
		p.Compression, p.FrameCount, p.FrameDuration = nil, 0, 0
	default:
		return p, invalid("不支持该输出格式")
	}
	return p, nil
}

func option(value string, labels map[string]string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if normalized, ok := labels[value]; ok {
		return normalized
	}
	return value
}

func invalid(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidTask, message)
}
