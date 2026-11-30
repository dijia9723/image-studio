package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSeparatesDevelopmentAndProduction(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("IMAGE_STUDIO_OPENAI_API_KEY", "production-key")
	t.Setenv("IMAGE_STUDIO_DEV_OPENAI_API_KEY", "development-key")
	t.Setenv("IMAGE_STUDIO_GEMINI_API_KEY", "production-gemini-key")
	t.Setenv("IMAGE_STUDIO_DEV_GEMINI_API_KEY", "")

	dev, err := Load("", true)
	if err != nil {
		t.Fatal(err)
	}
	prod, err := Load("", false)
	if err != nil {
		t.Fatal(err)
	}
	if dev.Addr() != "127.0.0.1:19724" || prod.Addr() != "127.0.0.1:19723" {
		t.Fatalf("unexpected addresses: dev=%s prod=%s", dev.Addr(), prod.Addr())
	}
	if dev.Storage.Database == prod.Storage.Database || dev.Storage.Images == prod.Storage.Images {
		t.Fatal("development and production share storage")
	}
	if dev.Generation.OpenAIKey() != "development-key" || prod.Generation.OpenAIKey() != "production-key" {
		t.Fatal("OpenAI key was read from the wrong environment")
	}
	if dev.Generation.GeminiKey() != "" || prod.Generation.GeminiKey() != "production-gemini-key" {
		t.Fatal("Gemini key was read from the wrong environment")
	}

	for path, content := range map[string]string{
		"server/config/config.dev.yaml": "server:\n  port: 21024\ngeneration:\n  max_concurrent_tasks: 2\n",
		"server/config/config.yaml":     "server:\n  port: 21023\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dev, err = Load("", true)
	if err != nil {
		t.Fatal(err)
	}
	prod, err = Load("", false)
	if err != nil {
		t.Fatal(err)
	}
	if dev.Server.Port != 21024 || prod.Server.Port != 21023 {
		t.Fatalf("wrong config selected: dev=%d prod=%d", dev.Server.Port, prod.Server.Port)
	}
	if dev.Generation.MaxConcurrentTasks != 2 || prod.Generation.MaxConcurrentTasks != 5 {
		t.Fatalf("unexpected concurrency: dev=%d prod=%d", dev.Generation.MaxConcurrentTasks, prod.Generation.MaxConcurrentTasks)
	}
}
