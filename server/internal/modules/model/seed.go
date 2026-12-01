package modelmodule

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
)

type seedModel struct {
	name, remote string
	edit, gif    bool
}

type seedProvider struct {
	name, protocol, baseURL, apiKey string
	models                          []seedModel
}

var gptSeedModels = []seedModel{
	{name: "GPT Image 2.6 Sunburst", remote: "gpt-image-2.6-sunburst", edit: true, gif: true},
	{name: "GPT Image 2.6 Flare", remote: "gpt-image-2.6-flare", edit: true, gif: true},
	{name: "GPT Image 2.5 Sunburst", remote: "gpt-image-2.5-sunburst", edit: true},
	{name: "GPT Image 2.5 Flare", remote: "gpt-image-2.5-flare", edit: true},
	{name: "GPT Image 2", remote: "gpt-image-2", edit: true},
}

var seedreamSeedModels = []seedModel{
	{name: "Seedream 5.0 Pro", remote: "seedream-5.0-pro", edit: true},
	{name: "Seedream 5.0 Pro X", remote: "seedream-5.0-pro-x", edit: true},
	{name: "Seedream 5.5", remote: "seedream-5.5", edit: true},
	{name: "Seedream 5.5 X", remote: "seedream-5.5-x", edit: true},
	{name: "Seedream 5.0 Lite X", remote: "seedream-5.0-lite-x", edit: true},
}

var geminiSeedModels = []seedModel{
	{name: "Nano Banana Pro", remote: "gemini-3-pro-image-preview", edit: true},
	{name: "Nano Banana 2", remote: "gemini-3.1-flash-image-preview", edit: true},
	{name: "Nano Banana 2.1", remote: "gemini-nano-banana-2.1", edit: true},
}

// SeedCustom 将配置中的中转服务注册为可编辑的自定义服务商与模型。
// 已存在相同协议与地址的服务商时复用，不覆盖用户在界面中的修改。
func (s *Service) SeedCustom(ctx context.Context, cfg config.GenerationConfig) error {
	key := cfg.OpenAIKey()
	geminiKey := cfg.GeminiKey()
	if geminiKey == "" {
		geminiKey = key
	}

	openaiURL := strings.TrimSpace(cfg.OpenAIBaseURL)
	geminiURL := strings.TrimSpace(cfg.GeminiBaseURL)
	host := hostOf(openaiURL)
	if host == "" {
		host = hostOf(geminiURL)
	}
	if host == "" {
		host = "自定义服务"
	}

	var specs []seedProvider
	if openaiURL != "" && key != "" {
		specs = append(specs,
			seedProvider{name: host + " · GPT Image", protocol: GPTImage, baseURL: openaiURL, apiKey: key, models: gptSeedModels},
			seedProvider{name: host + " · Seedream", protocol: Compatible, baseURL: openaiURL, apiKey: key, models: seedreamSeedModels},
		)
	}
	if geminiURL != "" && geminiKey != "" {
		specs = append(specs, seedProvider{name: host + " · Gemini", protocol: Gemini, baseURL: geminiURL, apiKey: geminiKey, models: geminiSeedModels})
	}

	for _, spec := range specs {
		if err := s.seedProvider(ctx, spec); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) seedProvider(ctx context.Context, spec seedProvider) error {
	db := s.db.WithContext(ctx)
	var provider model.Provider
	err := db.Where("protocol = ? AND base_url = ?", spec.protocol, spec.baseURL).First(&provider).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		provider = model.Provider{
			Name: spec.name, Protocol: spec.protocol, BaseURL: spec.baseURL, APIKey: spec.apiKey,
			CreatedAt: time.Now().Format(time.RFC3339Nano),
		}
		if err := db.Create(&provider).Error; err != nil {
			return err
		}
		if err := placeFirst(db, orderKindProvider, []int64{provider.ID}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	now := time.Now().Format(time.RFC3339Nano)
	createdIDs := make([]int64, 0, len(spec.models))
	for _, entry := range spec.models {
		var count int64
		if err := db.Model(&model.Model{}).
			Where("provider_id = ? AND remote_model = ?", provider.ID, entry.remote).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		providerID := provider.ID
		item := model.Model{
			Name: entry.name, RemoteModel: entry.remote, ProviderID: &providerID,
			SupportsEdit: entry.edit, SupportsGIF: entry.gif, Visible: true, CreatedAt: now,
		}
		if err := db.Create(&item).Error; err != nil {
			return err
		}
		createdIDs = append(createdIDs, item.ID)
	}
	return placeFirst(db, orderKindModel, createdIDs)
}

func hostOf(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Host
}
