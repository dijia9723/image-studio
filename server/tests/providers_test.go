package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"image-studio/server/internal/model"
)

func TestProviderWithMultipleModels(t *testing.T) {
	app := newTestApp(t)
	post := func(method, path string, body any) apiResponse {
		t.Helper()
		_, response := request(t, app, method, path, body)
		if response.Code != 0 {
			t.Fatalf("%s %s: %s", method, path, response.Message)
		}
		return response
	}
	var provider model.Provider
	settings := map[string]any{"name": "Shared", "protocol": "gpt-image", "base_url": "http://127.0.0.1:19991/v1", "api_key": "shared-secret"}
	created := post(http.MethodPost, "/api/providers", settings)
	if err := json.Unmarshal(created.Data, &provider); err != nil {
		t.Fatal(err)
	}
	if provider.ID != 1 || !provider.HasAPIKey || bytes.Contains(created.Data, []byte("shared-secret")) {
		t.Fatalf("provider response: %s", created.Data)
	}
	for _, remote := range []string{"alpha", "beta"} {
		post(http.MethodPost, "/api/models", map[string]any{"name": remote, "remote_model": remote, "provider_id": provider.ID})
	}
	first := post(http.MethodGet, "/api/models", nil)
	var models []model.Model
	if err := json.Unmarshal(first.Data, &models); err != nil {
		t.Fatal(err)
	}
	custom := 0
	for _, item := range models {
		if item.ProviderID != nil && *item.ProviderID == provider.ID {
			custom++
		}
	}
	if custom != 2 {
		t.Fatalf("models response: %s", first.Data)
	}
	for _, item := range models[:2] {
		if item.ProviderID == nil || *item.ProviderID != provider.ID || item.CreditCost != 0 || item.ProviderName != "Shared" {
			t.Fatalf("wrong provider for model: %+v", item)
		}
	}
	if _, denied := request(t, app, http.MethodDelete, "/api/providers/1", nil); denied.Code == 0 {
		t.Fatal("deleting provider with linked models should fail")
	}
	post(http.MethodPost, "/api/tasks", map[string]any{"model_id": models[0].ID, "prompt": "test"})
	settings["api_key"] = "rotated-secret"
	if _, denied := request(t, app, http.MethodPut, "/api/providers/1", settings); denied.Code == 0 {
		t.Fatal("rotating a credential during a queued task should fail")
	}
	post(http.MethodPost, "/api/tasks/1/cancel", nil)
	post(http.MethodPut, "/api/providers/1", settings)
	var saved model.Provider
	if err := app.DB.First(&saved, provider.ID).Error; err != nil || saved.APIKey != "rotated-secret" {
		t.Fatalf("rotation was not persisted: %v", err)
	}
}

func TestLegacyModelsMigrateToSharedProviders(t *testing.T) {
	db, err := model.Open(filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`CREATE TABLE models (
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, provider TEXT NOT NULL,
 base_url TEXT NOT NULL DEFAULT '', api_key TEXT NOT NULL DEFAULT '',
 remote_model TEXT, supports_edit NUMERIC, supports_gif NUMERIC,
 params TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
 )`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO models (id,name,provider,base_url,api_key,remote_model,params,created_at) VALUES
 (5,'Alpha','gpt-image','https://example.com/v1','key-a','alpha','','2026-01-01T00:00:00Z'),
 (6,'Beta','gpt-image','https://example.com/v1','key-a','beta','','2026-01-01T00:00:00Z'),
 (7,'Other account','gpt-image','https://example.com/v1','key-b','beta','','2026-01-01T00:00:00Z'),
 (8,'Older import','openai','https://example.com/v1','key-a',NULL,'{"model":"gpt-image-2.6-flare"}','2026-01-01T00:00:00Z')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Task{}); err != nil {
		t.Fatal(err)
	}
	record := model.Task{ID: 11, ModelID: 6, Prompt: "existing task", Status: model.TaskSucceeded}
	if err := db.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := model.Migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	var models []model.Model
	if err := db.Preload("Connection").Order("id").Find(&models).Error; err != nil {
		t.Fatal(err)
	}
	var providers []model.Provider
	if err := db.Find(&providers).Error; err != nil {
		t.Fatal(err)
	}
	if len(models) != 4 || len(providers) != 2 {
		t.Fatalf("%d models, %d providers", len(models), len(providers))
	}
	for i, item := range models {
		if item.ID != int64(i+5) || item.Connection == nil || item.LegacyAPIKey != "" {
			t.Fatalf("model identity or credential migration failed for ID %d", item.ID)
		}
	}
	if *models[0].ProviderID != *models[1].ProviderID || *models[0].ProviderID != *models[3].ProviderID || *models[0].ProviderID == *models[2].ProviderID {
		t.Fatal("legacy providers grouped incorrectly")
	}
	if models[3].RemoteModel != "gpt-image-2.6-flare" || !models[3].SupportsGIF {
		t.Fatal("older model capabilities lost")
	}
	if err := db.First(&record, 11).Error; err != nil || record.ModelID != 6 || record.ModelName != "Beta" {
		t.Fatalf("historical task association was lost: %+v, %v", record, err)
	}
}
