package modelmodule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/codex"
)

const (
	Compatible = "openai"
	GPTImage   = "gpt-image"
	Gemini     = "gemini"
	DashScope  = "dashscope"
	Codex      = "codex"
)

var (
	ErrInvalid = errors.New("invalid model configuration")
	ErrBuiltin = errors.New("built-in configuration")
	ErrInUse   = errors.New("configuration in use")
)

type Service struct {
	db           *gorm.DB
	builtins     []model.Provider
	presets      []model.Model
	codexBaseURL string
}

func NewService(db *gorm.DB, cfg config.GenerationConfig) *Service {
	provider := describeProvider(model.Provider{
		ID: -1, Name: "内置 OpenAI", Protocol: GPTImage, Builtin: true,
		BaseURL: defaultBaseURL(GPTImage, cfg.OpenAIBaseURL), APIKey: cfg.OpenAIKey(),
	})
	presets := []model.Model{
		{ID: -1, Name: "GPT Image 2.6 Sunburst", RemoteModel: "gpt-image-2.6-sunburst", Visible: true},
		{ID: -2, Name: "GPT Image 2.6 Flare", RemoteModel: "gpt-image-2.6-flare", Visible: true},
	}
	for i := range presets {
		presets[i].ProviderID = &provider.ID
		presets[i].Connection = &provider
		presets[i].SupportsEdit, presets[i].SupportsGIF = true, true
		presets[i].CreditCost = max(1, cfg.CostPerImage)
	}
	s := &Service{db: db, builtins: []model.Provider{provider}, presets: presets}
	for i := range s.presets {
		s.presets[i] = s.describeModel(s.presets[i])
	}
	return s
}

func (s *Service) SetCodexBaseURL(baseURL string) {
	s.codexBaseURL = baseURL
}

func (s *Service) VisibleCodexImageModels(ctx context.Context) ([]model.Model, error) {
	items := make([]model.Model, 0)
	providers := s.db.Model(&model.Provider{}).Select("id").Where("protocol = ?", Codex)
	if err := s.db.WithContext(ctx).Preload("Connection").
		Where("visible = ? AND provider_id IN (?)", true, providers).
		Order("id").Find(&items).Error; err != nil {
		return nil, err
	}
	positions, err := s.orderPositions(ctx, orderKindModel)
	if err != nil {
		return nil, err
	}
	items = s.describeModels(items)
	sortModelsByPosition(items, positions, nil)
	return items, nil
}

type Input struct {
	Name         string  `json:"name"`
	ProviderID   *int64  `json:"provider_id"`
	Provider     string  `json:"provider"`
	BaseURL      string  `json:"base_url"`
	APIKey       *string `json:"api_key"`
	RemoteModel  string  `json:"remote_model"`
	Params       string  `json:"params"`
	SupportsEdit bool    `json:"supports_edit"`
	SupportsGIF  bool    `json:"supports_gif"`
}

func (s *Service) List(ctx context.Context) ([]model.Model, error) {
	items := make([]model.Model, 0)
	if err := s.db.WithContext(ctx).Preload("Connection").Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	presets := make([]model.Model, len(s.presets))
	copy(presets, s.presets)
	hidden, err := s.hiddenBuiltins(ctx)
	if err != nil {
		return nil, err
	}
	positions, err := s.orderPositions(ctx, orderKindModel)
	if err != nil {
		return nil, err
	}
	providerRanks, err := s.providerRanks(ctx)
	if err != nil {
		return nil, err
	}
	for i := range presets {
		presets[i].Visible = !hidden[presets[i].ID]
	}
	result := append(s.describeModels(items), presets...)
	sortModelsByPosition(result, positions, providerRanks)
	return result, nil
}

func (s *Service) describeModels(items []model.Model) []model.Model {
	for i := range items {
		items[i] = s.describeModel(items[i])
	}
	return slices.DeleteFunc(items, func(item model.Model) bool {
		return item.Connection != nil && item.Connection.Protocol == Codex && !codex.IsImageModelID(item.RemoteModel)
	})
}

func (s *Service) hiddenBuiltins(ctx context.Context) (map[int64]bool, error) {
	var ids []int64
	if err := s.db.WithContext(ctx).Model(&model.HiddenModel{}).Pluck("model_id", &ids).Error; err != nil {
		return nil, err
	}
	hidden := make(map[int64]bool, len(ids))
	for _, id := range ids {
		hidden[id] = true
	}
	return hidden, nil
}

func (s *Service) Get(db *gorm.DB, id int64) (model.Model, error) {
	for _, item := range s.presets {
		if item.ID == id {
			var count int64
			if err := db.Model(&model.HiddenModel{}).Where("model_id = ?", id).Count(&count).Error; err != nil {
				return item, err
			}
			item.Visible = count == 0
			return item, nil
		}
	}
	var item model.Model
	err := db.Preload("Connection").First(&item, id).Error
	return s.describeModel(item), err
}

func (s *Service) describeModel(item model.Model) model.Model {
	if item.Connection == nil {
		return item
	}
	provider := s.describeProvider(*item.Connection)
	item.ProviderName = provider.Name
	item.Provider = provider.Protocol
	item.BaseURL = provider.BaseURL
	item.APIKey = provider.APIKey
	item.HasAPIKey = provider.HasAPIKey
	item.Builtin = provider.Builtin
	item.Available = provider.Available && item.RemoteModel != ""
	if item.Provider == Gemini {
		item.SupportsEdit, item.SupportsGIF = true, false
	}
	if item.Provider == DashScope {
		item.SupportsEdit, item.SupportsGIF = true, false
	}
	if item.Provider == Codex {
		if item.RemoteModel == codex.LegacyModelID && item.Name == "Codex 生图" {
			item.Name = codex.ModelName
		}
		item.RemoteModel = codex.CanonicalImageModelID(item.RemoteModel)
		if provider.ImageAPIBaseURL != "" {
			item.Provider, item.BaseURL = GPTImage, provider.ImageAPIBaseURL
			item.Available = provider.Available && codex.IsImageModelID(item.RemoteModel)
			item.JSONImageEdits = provider.ImageAPIAutomatic
		} else {
			item.Available = provider.Available && item.RemoteModel == codex.ModelID
			item.Params = ""
			item.SupportsGIF = false
		}
	}
	return item
}

func (s *Service) Save(ctx context.Context, id int64, input Input) (model.Model, error) {
	var item model.Model
	if id < 0 {
		return item, ErrBuiltin
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id != 0 {
			if err := tx.Preload("Connection").First(&item, id).Error; err != nil {
				return err
			}
			if err := ensureIdle(tx.Where("model_id = ?", id)); err != nil {
				return err
			}
		}
		item.Name = strings.TrimSpace(input.Name)
		item.RemoteModel = strings.TrimSpace(input.RemoteModel)
		item.SupportsEdit, item.SupportsGIF = input.SupportsEdit, input.SupportsGIF
		var extras map[string]json.RawMessage
		if raw := strings.TrimSpace(input.Params); raw != "" {
			if json.Unmarshal([]byte(raw), &extras) != nil || extras == nil {
				return fmt.Errorf("%w: 扩展参数必须是 JSON 对象", ErrInvalid)
			}
		}
		if item.RemoteModel == "" {
			_ = json.Unmarshal(extras["model"], &item.RemoteModel)
			item.RemoteModel = strings.TrimSpace(item.RemoteModel)
		}
		if item.Name == "" || item.RemoteModel == "" || strings.ContainsAny(item.RemoteModel, "\r\n") {
			return fmt.Errorf("%w: 请填写显示名称和上游模型 ID", ErrInvalid)
		}
		delete(extras, "model")
		provider, err := resolveProvider(tx, item, input)
		if err != nil {
			return err
		}
		if provider.Protocol == Codex {
			item.RemoteModel = codex.CanonicalImageModelID(item.RemoteModel)
			delete(extras, "session_model")
			if !codex.IsImageModelID(item.RemoteModel) {
				return fmt.Errorf("%w: 请输入以 gpt-image- 开头的有效图像模型 ID", ErrInvalid)
			}
			if (len(extras) != 0 || item.SupportsGIF) && s.describeProvider(provider).ImageAPIBaseURL == "" {
				return fmt.Errorf("%w: 配置 GPT Image API 后可设置扩展参数和 GIF", ErrInvalid)
			}
			modelIDs := []string{item.RemoteModel}
			if item.RemoteModel == codex.ModelID {
				modelIDs = append(modelIDs, codex.LegacyModelID)
			}
			var count int64
			if err := tx.Model(&model.Model{}).Where("provider_id = ? AND id <> ? AND remote_model IN ?", provider.ID, id, modelIDs).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return fmt.Errorf("%w: 该服务商已配置此图像模型 ID", ErrInvalid)
			}
		}
		item.Params = ""
		if len(extras) > 0 {
			encoded, err := json.Marshal(extras)
			if err != nil {
				return err
			}
			item.Params = string(encoded)
		}
		item.ProviderID, item.Connection = &provider.ID, &provider
		if id == 0 {
			item.Visible = true
			item.CreatedAt = time.Now().Format(time.RFC3339Nano)
			if err := tx.Omit("Connection").Create(&item).Error; err != nil {
				return err
			}
			return placeFirst(tx, orderKindModel, []int64{item.ID})
		}
		return tx.Omit("Connection").Save(&item).Error
	})
	return s.describeModel(item), err
}

func resolveProvider(tx *gorm.DB, item model.Model, input Input) (model.Provider, error) {
	var provider model.Provider
	if input.ProviderID != nil {
		if *input.ProviderID <= 0 {
			return provider, fmt.Errorf("%w: 请选择一个自定义服务商", ErrInvalid)
		}
		err := tx.First(&provider, *input.ProviderID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return provider, fmt.Errorf("%w: 所选服务商已不存在", ErrInvalid)
		}
		return provider, err
	}
	if input.Provider == "" {
		if item.Connection != nil {
			return *item.Connection, nil
		}
		return provider, fmt.Errorf("%w: 请选择服务商", ErrInvalid)
	}
	// 兼容旧客户端。旧接口修改连接时，模型改用匹配的服务商。
	protocol := strings.TrimSpace(input.Provider)
	if protocol == Codex {
		return provider, fmt.Errorf("%w: 请先在模型管理添加本地 Codex 服务", ErrInvalid)
	}
	key := ""
	if input.APIKey != nil {
		key = strings.TrimSpace(*input.APIKey)
	} else if item.Connection != nil {
		key = item.Connection.APIKey
	}
	provider = model.Provider{Name: item.Name, Protocol: protocol, BaseURL: defaultBaseURL(protocol, input.BaseURL), APIKey: key}
	if err := validateProvider(provider); err != nil {
		return provider, err
	}
	match := tx.Where("protocol = ? AND base_url = ? AND api_key = ?", protocol, provider.BaseURL, key)
	var existing model.Provider
	if err := match.First(&existing).Error; err == nil {
		return existing, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return provider, err
	}
	provider.CreatedAt = time.Now().Format(time.RFC3339Nano)
	if err := tx.Create(&provider).Error; err != nil {
		return provider, err
	}
	if err := placeFirst(tx, orderKindProvider, []int64{provider.ID}); err != nil {
		return provider, err
	}
	return provider, nil
}

func (s *Service) SetVisible(ctx context.Context, id int64, visible bool) (model.Model, error) {
	if id < 0 {
		var preset *model.Model
		for i := range s.presets {
			if s.presets[i].ID == id {
				preset = &s.presets[i]
				break
			}
		}
		if preset == nil {
			return model.Model{}, gorm.ErrRecordNotFound
		}
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if visible {
				return tx.Where("model_id = ?", id).Delete(&model.HiddenModel{}).Error
			}
			row := model.HiddenModel{ModelID: id}
			return tx.FirstOrCreate(&row).Error
		})
		item := *preset
		item.Visible = visible
		return item, err
	}
	var item model.Model
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Preload("Connection").First(&item, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Model{}).Where("id = ?", id).Update("visible", visible).Error; err != nil {
			return err
		}
		item.Visible = visible
		return nil
	})
	return s.describeModel(item), err
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id < 0 {
		return ErrBuiltin
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := ensureIdle(tx.Where("model_id = ?", id)); err != nil {
			return err
		}
		if err := deleteRecord(tx, &model.Model{}, id); err != nil {
			return err
		}
		return deleteOrderEntry(tx, orderKindModel, id)
	})
}

func deleteRecord(tx *gorm.DB, record any, id int64) error {
	result := tx.Delete(record, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func ensureIdle(query *gorm.DB) error {
	var count int64
	if err := query.Model(&model.Task{}).Where("status IN ?", []string{model.TaskQueued, model.TaskRunning}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ErrInUse
	}
	return nil
}
