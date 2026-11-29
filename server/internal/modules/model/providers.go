package modelmodule

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"image-studio/server/internal/model"
)

var ErrProviderHasModels = errors.New("provider has models")

type ProviderInput struct {
	Name     string  `json:"name"`
	Protocol string  `json:"protocol"`
	BaseURL  string  `json:"base_url"`
	APIKey   *string `json:"api_key"`
}

func (s *Service) ListProviders(ctx context.Context) ([]model.Provider, error) {
	items := make([]model.Provider, 0)
	if err := s.db.WithContext(ctx).Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	for i := range items {
		items[i] = describeProvider(items[i])
	}
	return append(items, s.builtins...), nil
}

func (s *Service) SaveProvider(ctx context.Context, id int64, input ProviderInput) (model.Provider, error) {
	var item model.Provider
	if id < 0 {
		return item, ErrBuiltin
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id != 0 {
			if err := tx.First(&item, id).Error; err != nil {
				return err
			}
		}
		previous := item
		item.Name, item.Protocol = strings.TrimSpace(input.Name), strings.TrimSpace(input.Protocol)
		item.BaseURL = defaultBaseURL(item.Protocol, input.BaseURL)
		if input.APIKey != nil {
			item.APIKey = strings.TrimSpace(*input.APIKey)
		}
		if err := validateProvider(item); err != nil {
			return err
		}
		if id == 0 {
			item.CreatedAt = time.Now().Format(time.RFC3339Nano)
			return tx.Create(&item).Error
		}
		if item.Protocol != previous.Protocol || item.BaseURL != previous.BaseURL || item.APIKey != previous.APIKey {
			models := tx.Model(&model.Model{}).Select("id").Where("provider_id = ?", id)
			if err := ensureIdle(tx.Where("model_id IN (?)", models)); err != nil {
				return err
			}
		}
		return tx.Save(&item).Error
	})
	return describeProvider(item), err
}

func (s *Service) DeleteProvider(ctx context.Context, id int64) error {
	if id < 0 {
		return ErrBuiltin
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.Model{}).Where("provider_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrProviderHasModels
		}
		return deleteRecord(tx, &model.Provider{}, id)
	})
}

func knownProtocol(protocol string) bool {
	return slices.Contains([]string{Compatible, GPTImage, Gemini}, protocol)
}

func defaultBaseURL(protocol, raw string) string {
	if base := strings.TrimSpace(raw); base != "" {
		return base
	}
	switch protocol {
	case GPTImage:
		return "https://api.openai.com/v1"
	case Gemini:
		return "https://generativelanguage.googleapis.com/v1beta"
	default:
		return ""
	}
}

func describeProvider(item model.Provider) model.Provider {
	item.HasAPIKey = item.APIKey != ""
	endpoint, err := ParseURL(item.BaseURL)
	item.Available = knownProtocol(item.Protocol) && err == nil &&
		(item.HasAPIKey || (!item.Builtin && endpoint.Hostname() != "api.openai.com" && endpoint.Hostname() != "generativelanguage.googleapis.com"))
	return item
}

func validateProvider(item model.Provider) error {
	if item.Name == "" {
		return fmt.Errorf("%w: 请填写服务商名称", ErrInvalid)
	}
	if !knownProtocol(item.Protocol) {
		return fmt.Errorf("%w: 请选择支持的接口协议", ErrInvalid)
	}
	_, err := ParseURL(item.BaseURL)
	return err
}

func ParseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("%w: Base URL 必须是有效的 HTTP(S) 地址", ErrInvalid)
	}
	for key := range u.Query() {
		if slices.Contains([]string{"key", "api_key", "api-key", "token", "access_token"}, strings.ToLower(key)) {
			return nil, fmt.Errorf("%w: 请在 API Key 字段填写凭证", ErrInvalid)
		}
	}
	return u, nil
}
