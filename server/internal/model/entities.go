package model

// Provider stores a connection shared by its models.
// HiddenModel 记录被隐藏的内置模型；内置模型不写入 models 表。
type HiddenModel struct {
	ModelID int64 `gorm:"primaryKey;autoIncrement:false" json:"model_id"`
}

// OrderEntry 保存服务商或模型的拖拽排序。内置实体没有数据库行，也通过该表记录顺序。
type OrderEntry struct {
	Kind     string `json:"kind" gorm:"primaryKey;not null"`
	EntityID int64  `json:"entity_id" gorm:"primaryKey;autoIncrement:false"`
	Position int    `json:"position" gorm:"not null;default:0;index"`
}

type Provider struct {
	ID                int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Name              string `json:"name" gorm:"not null"`
	Protocol          string `json:"protocol" gorm:"not null"`
	BaseURL           string `json:"base_url" gorm:"not null"`
	ImageAPIBaseURL   string `json:"image_api_base_url,omitempty" gorm:"-"`
	ImageAPIAutomatic bool   `json:"image_api_automatic,omitempty" gorm:"-"`
	APIKey            string `json:"-" gorm:"not null;default:''"`
	HasAPIKey         bool   `json:"has_api_key" gorm:"-"`
	Builtin           bool   `json:"builtin" gorm:"-"`
	Available         bool   `json:"available" gorm:"-"`
	CreatedAt         string `json:"created_at" gorm:"not null"`
}

// Model 表示用户导入的模型配置。
type Model struct {
	ID             int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Name           string    `json:"name" gorm:"not null"`
	ProviderID     *int64    `json:"provider_id" gorm:"index"`
	Connection     *Provider `json:"-" gorm:"foreignKey:ProviderID;constraint:OnDelete:RESTRICT"`
	ProviderName   string    `json:"provider_name" gorm:"-"`
	Provider       string    `json:"provider" gorm:"-"`
	BaseURL        string    `json:"base_url" gorm:"-"`
	APIKey         string    `json:"-" gorm:"-"`
	LegacyProvider string    `json:"-" gorm:"column:provider;not null;default:''"`
	LegacyBaseURL  string    `json:"-" gorm:"column:base_url;not null;default:''"`
	LegacyAPIKey   string    `json:"-" gorm:"column:api_key;not null;default:''"`
	RemoteModel    string    `json:"remote_model"`
	SupportsEdit   bool      `json:"supports_edit"`
	SupportsGIF    bool      `json:"supports_gif"`
	JSONImageEdits bool      `json:"-" gorm:"-"`
	Visible        bool      `json:"visible" gorm:"not null;default:true"`
	HasAPIKey      bool      `json:"has_api_key" gorm:"-"`
	Builtin        bool      `json:"builtin" gorm:"-"`
	Available      bool      `json:"available" gorm:"-"`
	CreditCost     int64     `json:"credit_cost" gorm:"-"`
	Params         string    `json:"params" gorm:"not null;default:''"`
	CreatedAt      string    `json:"created_at" gorm:"not null"`
}

// 任务状态。
const (
	TaskQueued    = "queued"
	TaskRunning   = "running"
	TaskSucceeded = "succeeded"
	TaskFailed    = "failed"
	TaskCanceled  = "canceled"
)

const (
	TaskTypeGeneration = "generation"
	TaskTypeImport     = "import"
)

// Task 表示一次图片生成或导入任务。
type Task struct {
	ID             int64   `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID      *int64  `json:"project_id" gorm:"index"`
	Type           string  `json:"type" gorm:"not null;default:generation"`
	ModelID        int64   `json:"model_id" gorm:"not null;index"`
	ModelName      string  `json:"model_name"`
	CreditsCharged *int64  `json:"credits_charged"`
	ImageIDs       []int64 `json:"image_ids" gorm:"-"`
	Prompt         string  `json:"prompt" gorm:"not null"`
	Params         string  `json:"params" gorm:"not null;default:''"`
	Status         string  `json:"status" gorm:"not null;default:'queued';index"`
	Progress       int     `json:"progress" gorm:"not null;default:0"`
	Error          string  `json:"error" gorm:"not null;default:''"`
	ImageID        *int64  `json:"image_id"`
	CreatedAt      string  `json:"created_at" gorm:"not null"`
	UpdatedAt      string  `json:"updated_at" gorm:"not null"`
}

// TaskImage 将放入任务画布的素材与任务关联，同时保留素材原有的任务归属。
type TaskImage struct {
	TaskID  int64 `gorm:"primaryKey;autoIncrement:false"`
	ImageID int64 `gorm:"primaryKey;autoIncrement:false;index"`
}

type TaskInput struct {
	TaskID           int64 `gorm:"primaryKey;autoIncrement:false"`
	Image            []byte
	MIME             string
	Mask             []byte
	AdditionalImages []TaskReferenceImage `gorm:"serializer:json"`
}

type TaskReferenceImage struct {
	Data []byte `json:"data"`
	MIME string `json:"mime"`
}

func (input TaskInput) ReferenceImages() []TaskReferenceImage {
	if len(input.Image) == 0 {
		return nil
	}
	return append([]TaskReferenceImage{{Data: input.Image, MIME: input.MIME}}, input.AdditionalImages...)
}

// TaskExchange keeps the original request and a readable preview of the upstream response.
type TaskExchange struct {
	TaskID              int64  `gorm:"primaryKey;autoIncrement:false" json:"-"`
	URL                 string `json:"url"`
	AuthHeader          string `json:"auth_header,omitempty"`
	RequestContentType  string `json:"request_content_type"`
	RequestBody         []byte `json:"-"`
	RequestPreview      string `json:"request_preview"`
	ResponseStatus      int    `json:"response_status,omitempty"`
	ResponseContentType string `json:"response_content_type,omitempty"`
	ResponsePreview     string `json:"response_preview,omitempty"`
}

// Image 表示本地保存的图片。
type Image struct {
	ID        int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	TaskID    *int64 `json:"task_id" gorm:"index"`
	FileName  string `json:"file_name" gorm:"not null"`
	Path      string `json:"-" gorm:"not null"`
	Width     int    `json:"width" gorm:"not null;default:0"`
	Height    int    `json:"height" gorm:"not null;default:0"`
	Format    string `json:"format" gorm:"not null;default:'png'"`
	Size      int64  `json:"size" gorm:"not null;default:0"`
	Prompt    string `json:"prompt" gorm:"-"`
	CreatedAt string `json:"created_at" gorm:"not null"`
}

// CreditAccount 表示本地积分账户。
type CreditAccount struct {
	ID        int64  `json:"-" gorm:"primaryKey"`
	Balance   int64  `json:"balance" gorm:"not null;default:0"`
	UpdatedAt string `json:"updated_at" gorm:"not null;default:''"`
}

// CreditLog 表示积分变动流水。
type CreditLog struct {
	ID        int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Change    int64  `json:"change" gorm:"not null"`
	Balance   int64  `json:"balance" gorm:"not null"`
	Reason    string `json:"reason" gorm:"not null"`
	CreatedAt string `json:"created_at" gorm:"not null"`
}

// RedeemCode 表示兑换码。
type RedeemCode struct {
	ID        int64   `json:"id" gorm:"primaryKey;autoIncrement"`
	Code      string  `json:"code" gorm:"not null;uniqueIndex"`
	Credits   int64   `json:"credits" gorm:"not null"`
	UsedAt    *string `json:"used_at"`
	CreatedAt string  `json:"created_at" gorm:"not null"`
}

// Order 表示购买内置模型的订单。
type Order struct {
	ID        int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	Product   string `json:"product" gorm:"not null"`
	Amount    int64  `json:"amount" gorm:"not null"`
	Credits   int64  `json:"credits" gorm:"not null"`
	Status    string `json:"status" gorm:"not null;default:'pending'"`
	CreatedAt string `json:"created_at" gorm:"not null"`
}

// Project 表示按主题组织的素材集合。
type Project struct {
	ID          int64   `json:"id" gorm:"primaryKey;autoIncrement"`
	Name        string  `json:"name" gorm:"not null"`
	Description string  `json:"description" gorm:"not null;default:''"`
	ImageCount  int     `json:"image_count" gorm:"-"`
	Covers      []int64 `json:"covers" gorm:"-"`
	CreatedAt   string  `json:"created_at" gorm:"not null"`
	UpdatedAt   string  `json:"updated_at" gorm:"not null"`
}

// ProjectImage 表示项目与图片的关联。
type ProjectImage struct {
	ProjectID int64  `json:"project_id" gorm:"primaryKey"`
	ImageID   int64  `json:"image_id" gorm:"primaryKey"`
	CreatedAt string `json:"created_at" gorm:"not null"`
}
