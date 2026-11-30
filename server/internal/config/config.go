package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	productionPort            = 19723
	developmentPort           = 19724
	DefaultMaxConcurrentTasks = 5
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
	UpstreamTimeout    time.Duration `yaml:"upstream_timeout"`
	MaxConcurrentTasks int           `yaml:"max_concurrent_tasks"`
	development        bool
}

func (c GenerationConfig) OpenAIKey() string {
	return c.apiKey(c.OpenAIAPIKey, "OPENAI_API_KEY")
}

func (c GenerationConfig) GeminiKey() string {
	return c.apiKey(c.GeminiAPIKey, "GEMINI_API_KEY")
}

func (c GenerationConfig) apiKey(value, name string) string {
	if key := strings.TrimSpace(value); key != "" {
		return key
	}
	prefix := "IMAGE_STUDIO_"
	if c.development {
		prefix = "IMAGE_STUDIO_DEV_"
	}
	return strings.TrimSpace(os.Getenv(prefix + name))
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
			Port: productionPort,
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
		Generation: GenerationConfig{
			CostPerImage: 10, UpstreamTimeout: 30 * time.Minute, MaxConcurrentTasks: DefaultMaxConcurrentTasks,
		},
	}
}

// Load 读取配置文件，文件不存在时回退到默认配置。
func Load(path string, development bool) (Config, error) {
	cfg := Default()
	defaultPath := "server/config/config.yaml"
	if development {
		defaultPath = "server/config/config.dev.yaml"
		cfg.App.Name = "Image Studio dev"
		cfg.Server.Port = developmentPort
		cfg.Storage = StorageConfig{
			Database: "server/data-dev/image-studio.db",
			Images:   "server/data-dev/images",
		}
		cfg.Generation.development = true
	}
	if path == "" {
		path = defaultPath
	}
	defaultPort := cfg.Server.Port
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
	if cfg.Server.Port == 0 {
		cfg.Server.Port = defaultPort
	}
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return cfg, fmt.Errorf("%s: 无效的 server.port %d", path, cfg.Server.Port)
	}
	return cfg, nil
}

// Addr 返回 HTTP 监听地址。
func (c Config) Addr() string {
	port := c.Server.Port
	if port == 0 {
		port = productionPort
	}
	return net.JoinHostPort(c.Server.Host, strconv.Itoa(port))
}

func (c Config) LocalCodexBaseURL() string {
	if !IsLoopbackHost(c.Server.Host) {
		return ""
	}
	return "http://" + c.Addr() + "/v1"
}

func IsLoopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}
