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

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/codex"
)

var (
	ErrProviderHasModels = errors.New("provider has models")
	ErrCodexSync         = errors.New("codex model sync failed")
)

type ProviderInput struct {
	Name            string  `json:"name"`
	Protocol        string  `json:"protocol"`
	BaseURL         string  `json:"base_url"`
	ImageAPIBaseURL *string `json:"image_api_base_url"`
	APIKey          *string `json:"api_key"`
}

type ModelSyncResult struct {
	Added int `json:"added"`
}

func (s *Service) SyncProviderModels(ctx context.Context, id int64) (ModelSyncResult, error) {
	if id < 0 {
		return ModelSyncResult{}, ErrBuiltin
	}
	db := s.db.WithContext(ctx)
	if err := s.checkCodexProvider(db, id); err != nil {
		return ModelSyncResult{}, err
	}
	catalog, err := codex.ListImageModels(ctx)
	if err != nil {
		return ModelSyncResult{}, fmt.Errorf("%w: %s", ErrCodexSync, err)
	}
	var result ModelSyncResult
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := s.checkCodexProvider(tx, id); err != nil {
			return err
		}
		var existing []string
		if err := tx.Model(&model.Model{}).Where("provider_id = ?", id).Pluck("remote_model", &existing).Error; err != nil {
			return err
		}
		known := make(map[string]bool, len(existing))
		for _, name := range existing {
			known[codex.CanonicalImageModelID(name)] = true
		}
		now := time.Now().Format(time.RFC3339Nano)
		added := make([]model.Model, 0, len(catalog))
		for _, item := range catalog {
			if !known[item.ID] {
				added = append(added, model.Model{
					ProviderID: &id, Name: item.Name, RemoteModel: item.ID, SupportsEdit: true,
					Visible: true, CreatedAt: now,
				})
			}
		}
		createdIDs := make([]int64, 0, len(added))
		for index := range added {
			if err := tx.Create(&added[index]).Error; err != nil {
				return err
			}
			createdIDs = append(createdIDs, added[index].ID)
		}
		if err := placeFirst(tx, orderKindModel, createdIDs); err != nil {
			return err
		}
		result.Added = len(added)
		return nil
	})
	return result, err
}

func (s *Service) checkCodexProvider(db *gorm.DB, id int64) error {
	var provider model.Provider
	if err := db.Select("id", "protocol").First(&provider, id).Error; err != nil {
		return err
	}
	if provider.Protocol != Codex {
		return fmt.Errorf("%w: 请选择本地 Codex 服务同步模型", ErrInvalid)
	}
	if s.codexBaseURL == "" {
		return fmt.Errorf("%w: 本地服务需要 Image Studio 监听本机回环地址", ErrInvalid)
	}
	return nil
}

func (s *Service) ListProviders(ctx context.Context) ([]model.Provider, error) {
	items := make([]model.Provider, 0)
	if err := s.db.WithContext(ctx).Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	positions, err := s.orderPositions(ctx, orderKindProvider)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i] = s.describeProvider(items[i])
	}
	result := append(items, s.builtins...)
	sortProvidersByPosition(result, positions)
	return result, nil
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
		if id != 0 && (item.Protocol == Codex || previous.Protocol == Codex) && item.Protocol != previous.Protocol {
			return fmt.Errorf("%w: 本地服务的类型不能修改", ErrInvalid)
		}
		if item.Protocol == Codex {
			if s.codexBaseURL == "" {
				return fmt.Errorf("%w: 本地服务需要 Image Studio 监听本机回环地址", ErrInvalid)
			}
			item.BaseURL = previous.BaseURL
			if input.ImageAPIBaseURL != nil {
				item.BaseURL = strings.TrimSpace(*input.ImageAPIBaseURL)
			}
			if item.BaseURL == "" {
				item.APIKey = ""
			} else if err := s.validateCodexImageAPI(item.BaseURL); err != nil {
				return err
			}
		}
		if err := validateProvider(item); err != nil {
			return err
		}
		if id == 0 {
			item.CreatedAt = time.Now().Format(time.RFC3339Nano)
			if item.Protocol != Codex {
				if err := tx.Create(&item).Error; err != nil {
					return err
				}
				return placeFirst(tx, orderKindProvider, []int64{item.ID})
			}
			var count int64
			if err := tx.Model(&model.Provider{}).Where("protocol = ?", Codex).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return fmt.Errorf("%w: 已添加本地 Codex 服务", ErrInvalid)
			}
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
			if err := placeFirst(tx, orderKindProvider, []int64{item.ID}); err != nil {
				return err
			}
			created := model.Model{
				ProviderID: &item.ID, Name: codex.ModelName, RemoteModel: codex.ModelID,
				SupportsEdit: true, Visible: true, CreatedAt: item.CreatedAt,
			}
			if err := tx.Create(&created).Error; err != nil {
				return err
			}
			return placeFirst(tx, orderKindModel, []int64{created.ID})
		}
		if item.Protocol != previous.Protocol || item.BaseURL != previous.BaseURL || item.APIKey != previous.APIKey {
			models := tx.Model(&model.Model{}).Select("id").Where("provider_id = ?", id)
			if err := ensureIdle(tx.Where("model_id IN (?)", models)); err != nil {
				return err
			}
		}
		return tx.Save(&item).Error
	})
	return s.describeProvider(item), err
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
		if err := deleteRecord(tx, &model.Provider{}, id); err != nil {
			return err
		}
		return deleteOrderEntry(tx, orderKindProvider, id)
	})
}

func knownProtocol(protocol string) bool {
	return slices.Contains([]string{Compatible, GPTImage, Gemini, DashScope, Codex}, protocol)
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
	case DashScope:
		return "https://dashscope.aliyuncs.com/api/v1"
	default:
		return ""
	}
}

func describeProvider(item model.Provider) model.Provider {
	item.HasAPIKey = item.APIKey != ""
	endpoint, err := ParseURL(item.BaseURL)
	official := endpoint != nil && (endpoint.Hostname() == "api.openai.com" ||
		endpoint.Hostname() == "generativelanguage.googleapis.com" || endpoint.Hostname() == "dashscope.aliyuncs.com")
	item.Available = knownProtocol(item.Protocol) && err == nil &&
		(item.HasAPIKey || (!item.Builtin && !official))
	return item
}

func (s *Service) describeProvider(item model.Provider) model.Provider {
	if item.Protocol == Codex {
		detectedCLI := item.BaseURL == "" && s.codexBaseURL != "" && codex.Installed()
		if detectedCLI {
			baseURL, key := codex.LocalImageAPI()
			if baseURL != "" && s.validateCodexImageAPI(baseURL) == nil {
				item.BaseURL, item.APIKey, item.ImageAPIAutomatic = baseURL, key, true
			}
		}
		if item.BaseURL == "" {
			item.Available = detectedCLI
		} else {
			item = describeProvider(item)
			item.Available = item.Available && s.validateCodexImageAPI(item.BaseURL) == nil
		}
		item.ImageAPIBaseURL, item.BaseURL = item.BaseURL, s.codexBaseURL
		item.Available = s.codexBaseURL != "" && item.Available
		return item
	}
	return describeProvider(item)
}

func (s *Service) validateCodexImageAPI(raw string) error {
	endpoint, err := ParseURL(raw)
	if err != nil {
		return err
	}
	local, err := url.Parse(s.codexBaseURL)
	port := endpoint.Port()
	if port == "" {
		port = "80"
		if endpoint.Scheme == "https" {
			port = "443"
		}
	}
	if err == nil && config.IsLoopbackHost(strings.TrimSuffix(endpoint.Hostname(), ".")) &&
		port == local.Port() {
		return fmt.Errorf("%w: GPT Image API 请填写上游地址", ErrInvalid)
	}
	return nil
}

func validateProvider(item model.Provider) error {
	if item.Name == "" {
		return fmt.Errorf("%w: 请填写服务商名称", ErrInvalid)
	}
	if !knownProtocol(item.Protocol) {
		return fmt.Errorf("%w: 请选择支持的接口协议", ErrInvalid)
	}
	if item.Protocol == Codex {
		return nil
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
