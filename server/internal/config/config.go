package config

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 是应用的全部配置，来源为 YAML 文件。
type Config struct {
	App        AppConfig        `yaml:"app"`
	Server     ServerConfig     `yaml:"server"`
	Storage    StorageConfig    `yaml:"storage"`
	Cloud      CloudConfig      `yaml:"cloud"`
	Generation GenerationConfig `yaml:"generation"`
	Credits    CreditsConfig    `yaml:"credits"`
}

type AppConfig struct {
	Name string `yaml:"name"`
}

type ServerConfig struct {
	Host         string   `yaml:"host"`
	Port         int      `yaml:"port"`
	Mode         string   `yaml:"mode"`
	AllowOrigins []string `yaml:"allow_origins"`
}

type StorageConfig struct {
	Database string `yaml:"database"`
	Images   string `yaml:"images"`
}

type CloudConfig struct {
	BaseURL string `yaml:"base_url"`
	Token   string `yaml:"token"`
}

type GenerationConfig struct {
	CostPerImage  int64  `yaml:"cost_per_image"`
	OpenAIBaseURL string `yaml:"openai_base_url"`
	OpenAIAPIKey  string `yaml:"openai_api_key"`
	GeminiBaseURL string `yaml:"gemini_base_url"`
	GeminiAPIKey  string `yaml:"gemini_api_key"`
	// UpstreamTimeout 是单次上游生成请求的最长等待时间。
	UpstreamTimeout time.Duration `yaml:"upstream_timeout"`
}

type CreditsConfig struct {
	RedeemCodes map[string]int64 `yaml:"redeem_codes"`
}

// Default 返回可运行的默认配置。
func Default() Config {
	return Config{
		App: AppConfig{Name: "Image Studio"},
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 19723,
			Mode: "debug",
			AllowOrigins: []string{
				"http://localhost:9245",
				"http://127.0.0.1:9245",
				"http://wails.localhost",
				"https://wails.localhost",
			},
		},
		Storage: StorageConfig{
			Database: "server/data/image-studio.db",
			Images:   "server/data/images",
		},
		Generation: GenerationConfig{CostPerImage: 10, UpstreamTimeout: 30 * time.Minute},
	}
}

// Load 读取配置文件，文件不存在时回退到默认配置。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Addr 返回 HTTP 监听地址。
func (c Config) Addr() string {
	return c.Server.Host + ":" + itoa(c.Server.Port)
}

func itoa(v int) string {
	if v == 0 {
		return "19723"
	}
	digits := make([]byte, 0, 5)
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	return string(digits)
}
