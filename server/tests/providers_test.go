package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"image-studio/server/internal/model"
)

func TestLocalCodexProviderAndAPI(t *testing.T) {
	t.Setenv("IMAGE_STUDIO_CODEX_BIN", filepath.Join(t.TempDir(), "missing-codex.exe"))
	app := newTestApp(t)
	localAPI := func(method, path, host, peer, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		req.RemoteAddr = peer
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		return rec
	}
	const path = "/v1/images/generations"
	const body = `{"model":"gpt-image-2","prompt":"A cup"}`
	generate := func(body string) *httptest.ResponseRecorder {
		return localAPI(http.MethodPost, path, "127.0.0.1", "127.0.0.1:2222", body)
	}
	if result := generate(body); result.Code != http.StatusNotFound {
		t.Fatalf("unconfigured service: %d %s", result.Code, result.Body.String())
	}
	input := map[string]any{"name": "Local Codex", "protocol": "codex", "api_key": "ignore-me", "base_url": "https://example.com"}
	_, created := request(t, app, http.MethodPost, "/api/providers", input)
	var provider model.Provider
	if created.Code != 0 || json.Unmarshal(created.Data, &provider) != nil ||
		provider.BaseURL != "http://127.0.0.1:19723/v1" || provider.HasAPIKey || provider.Available {
		t.Fatalf("provider response: %+v", created)
	}
	_, duplicate := request(t, app, http.MethodPost, "/api/providers", input)
	if duplicate.Code == 0 {
		t.Fatal("allowed a duplicate local service")
	}
	var saved model.Model
	if err := app.DB.Where("provider_id = ?", provider.ID).First(&saved).Error; err != nil ||
		saved.Name != "GPT Image 2" || saved.RemoteModel != "gpt-image-2" || !saved.Visible || !saved.SupportsEdit {
		t.Fatalf("default local model: %+v, %v", saved, err)
	}
	if err := app.DB.Model(&saved).Updates(map[string]any{
		"name": "Codex 生图", "remote_model": "codex-image", "params": `{"session_model":"gpt-5.4-mini"}`,
	}).Error; err != nil {
		t.Fatal(err)
	}
	catalog := localAPI(http.MethodGet, "/v1/models", "127.0.0.1", "127.0.0.1:2222", "")
	var modelsList struct {
		Data []struct{ ID string }
	}
	if catalog.Code != http.StatusOK || json.Unmarshal(catalog.Body.Bytes(), &modelsList) != nil ||
		len(modelsList.Data) != 1 || modelsList.Data[0].ID != "gpt-image-2" {
		t.Fatalf("local image catalog: %d %s", catalog.Code, catalog.Body.String())
	}
	_, modelsResponse := request(t, app, http.MethodGet, "/api/models", nil)
	var models []model.Model
	if modelsResponse.Code != 0 || json.Unmarshal(modelsResponse.Data, &models) != nil ||
		len(models) == 0 || models[0].ID != saved.ID || models[0].Name != "GPT Image 2" ||
		models[0].RemoteModel != "gpt-image-2" || models[0].Params != "" {
		t.Fatalf("legacy local model response: %s", modelsResponse.Data)
	}
	localEndpoint := "/api/models/" + strconv.FormatInt(saved.ID, 10)
	modelInput := map[string]any{
		"name": "GPT Image 2", "provider_id": provider.ID, "remote_model": "codex-image", "supports_edit": true,
		"params": `{"session_model":"gpt-5.4-mini"}`,
	}
	_, updated := request(t, app, http.MethodPut, localEndpoint, modelInput)
	var described model.Model
	if updated.Code != 0 || json.Unmarshal(updated.Data, &described) != nil ||
		described.RemoteModel != "gpt-image-2" || described.Params != "" {
		t.Fatalf("legacy local model update: %+v", updated)
	}
	modelInput["remote_model"] = "gpt-6.2-sol"
	_, invalid := request(t, app, http.MethodPut, localEndpoint, modelInput)
	if invalid.Code == 0 {
		t.Fatal("accepted a text model as a local image model")
	}
	modelInput["remote_model"] = "gpt-image-2.6-flare"
	_, edited := request(t, app, http.MethodPut, localEndpoint, modelInput)
	if edited.Code != 0 || json.Unmarshal(edited.Data, &described) != nil ||
		described.ID != saved.ID || described.RemoteModel != "gpt-image-2.6-flare" {
		t.Fatalf("edited local image ID: %+v", edited)
	}
	modelInput["remote_model"] = "gpt-image-2"
	if _, reset := request(t, app, http.MethodPut, localEndpoint, modelInput); reset.Code != 0 {
		t.Fatalf("restore local model: %+v", reset)
	}
	syncEndpoint := "/api/providers/" + strconv.FormatInt(provider.ID, 10) + "/sync-models"
	if _, failed := request(t, app, http.MethodPost, syncEndpoint, nil); failed.Code == 0 || !strings.Contains(failed.Message, "未找到 Codex CLI") {
		t.Fatalf("sync without CLI: %+v", failed)
	}
	for _, tc := range []struct{ host, peer string }{
		{"127.0.0.1", "192.0.2.1:2222"}, {"other.example", "127.0.0.1:2222"},
	} {
		result := localAPI(http.MethodPost, path, tc.host, tc.peer, body)
		if result.Code != http.StatusForbidden {
			t.Fatalf("nonlocal %s from %s: %d", tc.host, tc.peer, result.Code)
		}
	}
	if result := generate(`{"model":"gpt-image-2","prompt":"A cup","output_format":"jpeg"}`); result.Code != http.StatusBadRequest {
		t.Fatalf("unsupported format: %d %s", result.Code, result.Body.String())
	}
	if result := generate(`{"model":"gpt-6.2-sol","prompt":"A cup"}`); result.Code != http.StatusNotFound {
		t.Fatalf("non-image ID: %d %s", result.Code, result.Body.String())
	}
	if result := generate(body); result.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing CLI: %d %s", result.Code, result.Body.String())
	}
	if result := generate(`{"model":"codex-image","prompt":"A cup"}`); result.Code != http.StatusServiceUnavailable {
		t.Fatalf("legacy alias: %d %s", result.Code, result.Body.String())
	}
	if err := app.DB.Model(&saved).Update("visible", false).Error; err != nil {
		t.Fatal(err)
	}
	if result := generate(body); result.Code != http.StatusNotFound {
		t.Fatalf("disabled service: %d %s", result.Code, result.Body.String())
	}

	mixed := []model.Model{
		{ProviderID: &provider.ID, Name: "Flare", RemoteModel: "gpt-image-2.6-flare", Visible: true},
		{ProviderID: &provider.ID, Name: "Sunburst", RemoteModel: "gpt-image-2.6-sunburst", Visible: true},
		{ProviderID: &provider.ID, Name: "Text", RemoteModel: "gpt-6.2-sol", Visible: true},
		{ProviderID: &provider.ID, Name: "Invalid prefix", RemoteModel: "gpt-image-", Visible: true},
		{ProviderID: &provider.ID, Name: "Prefix in middle", RemoteModel: "vendor/gpt-image-2", Visible: true},
	}
	if err := app.DB.Create(&mixed).Error; err != nil {
		t.Fatal(err)
	}
	catalog = localAPI(http.MethodGet, "/v1/models", "127.0.0.1", "127.0.0.1:2222", "")
	if catalog.Code != http.StatusOK || json.Unmarshal(catalog.Body.Bytes(), &modelsList) != nil ||
		len(modelsList.Data) != 2 || modelsList.Data[0].ID != "gpt-image-2.6-flare" ||
		modelsList.Data[1].ID != "gpt-image-2.6-sunburst" {
		t.Fatalf("prefix-filtered local catalog: %d %s", catalog.Code, catalog.Body.String())
	}
	_, modelsResponse = request(t, app, http.MethodGet, "/api/models", nil)
	if modelsResponse.Code != 0 || json.Unmarshal(modelsResponse.Data, &models) != nil {
		t.Fatalf("model management response: %s", modelsResponse.Data)
	}
	localIDs := make([]string, 0)
	for _, item := range models {
		if item.Provider == "codex" {
			localIDs = append(localIDs, item.RemoteModel)
		}
	}
	if !slices.Equal(localIDs, []string{"gpt-image-2.6-sunburst", "gpt-image-2.6-flare", "gpt-image-2"}) {
		t.Fatalf("prefix-filtered model management: %v", localIDs)
	}
	if result := generate(`{"model":"gpt-image-2.6-flare","prompt":"A cup"}`); result.Code != http.StatusUnprocessableEntity {
		t.Fatalf("local variant without CLI support: %d %s", result.Code, result.Body.String())
	}
}

func TestLocalCodexUsesConfiguredImageGateway(t *testing.T) {
	t.Setenv("IMAGE_STUDIO_CODEX_BIN", filepath.Join(t.TempDir(), "missing-codex.exe"))
	app := newTestApp(t)
	const modelID = "gpt-image-2.6-flare"
	const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/iZk9HQAAAABJRU5ErkJggg=="
	const key = "local-image-gateway-key"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model        string `json:"model"`
			OutputFormat string `json:"output_format"`
			Quality      string `json:"quality"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode image request: %v", err)
		}
		if r.URL.Path != "/v1/images/generations" || r.Header.Get("Authorization") != "Bearer "+key ||
			input.Model != modelID || input.OutputFormat != "png" || input.Quality != "high" {
			t.Errorf("unexpected upstream request: %s %+v", r.URL.Path, input)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + png + `"}]}`))
	}))
	t.Cleanup(upstream.Close)

	settings := map[string]any{"name": "Local Codex", "protocol": "codex"}
	_, created := request(t, app, http.MethodPost, "/api/providers", settings)
	var provider model.Provider
	if created.Code != 0 || json.Unmarshal(created.Data, &provider) != nil {
		t.Fatalf("create provider: %+v", created)
	}
	_, createdModel := request(t, app, http.MethodPost, "/api/models", map[string]any{
		"provider_id": provider.ID, "name": "My Flare", "remote_model": modelID, "supports_edit": true,
	})
	var flare model.Model
	if createdModel.Code != 0 || json.Unmarshal(createdModel.Data, &flare) != nil || flare.Available {
		t.Fatalf("create unconfigured model: %+v", createdModel)
	}

	providerPath := "/api/providers/" + strconv.FormatInt(provider.ID, 10)
	settings["image_api_base_url"] = "http://localhost:19723/v1/images/generations"
	if _, self := request(t, app, http.MethodPut, providerPath, settings); self.Code == 0 {
		t.Fatal("allowed configuring Image Studio as its own upstream")
	}
	settings["image_api_base_url"], settings["api_key"] = upstream.URL, key
	_, configured := request(t, app, http.MethodPut, providerPath, settings)
	if configured.Code != 0 || json.Unmarshal(configured.Data, &provider) != nil ||
		!provider.Available || !provider.HasAPIKey || provider.ImageAPIBaseURL != upstream.URL ||
		!strings.HasPrefix(provider.BaseURL, "http://127.0.0.1:19723/") || bytes.Contains(configured.Data, []byte(key)) {
		t.Fatalf("configure image API: %+v", configured)
	}
	_, modelList := request(t, app, http.MethodGet, "/api/models", nil)
	var models []model.Model
	if err := json.Unmarshal(modelList.Data, &models); err != nil || !slices.ContainsFunc(models, func(item model.Model) bool {
		return item.ID == flare.ID && item.ProviderID != nil && *item.ProviderID == provider.ID &&
			item.Available && item.Name == "My Flare" && item.SupportsEdit && item.CreditCost == 0
	}) {
		t.Fatalf("workbench models: %s", modelList.Data)
	}

	local := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:2222"
		recorder := httptest.NewRecorder()
		app.Handler().ServeHTTP(recorder, req)
		return recorder
	}
	generate := func() *httptest.ResponseRecorder {
		return local(http.MethodPost, "/v1/images/generations", `{"model":"`+modelID+`","prompt":"A cup","quality":"high","output_format":"png"}`)
	}
	visibility := "/api/models/" + strconv.FormatInt(flare.ID, 10) + "/visibility"
	if _, hidden := request(t, app, http.MethodPatch, visibility, map[string]bool{"visible": false}); hidden.Code != 0 {
		t.Fatalf("hide Flare: %+v", hidden)
	}
	if catalog := local(http.MethodGet, "/v1/models", ""); catalog.Code != http.StatusOK || strings.Contains(catalog.Body.String(), modelID) {
		t.Fatalf("hidden model in catalog: %d %s", catalog.Code, catalog.Body.String())
	}
	if result := generate(); result.Code != http.StatusNotFound {
		t.Fatalf("hidden model executed: %d %s", result.Code, result.Body.String())
	}
	if _, shown := request(t, app, http.MethodPatch, visibility, map[string]bool{"visible": true}); shown.Code != 0 {
		t.Fatalf("show Flare: %+v", shown)
	}
	if result := generate(); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), png) {
		t.Fatalf("exact local model dispatch: %d %s", result.Code, result.Body.String())
	}

	codexHome := t.TempDir()
	codexExecutable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", codexHome)
	t.Setenv("IMAGE_STUDIO_CODEX_BIN", codexExecutable)
	if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte("openai_base_url = "+strconv.Quote(upstream.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"`+key+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings["image_api_base_url"] = ""
	delete(settings, "api_key")
	_, automatic := request(t, app, http.MethodPut, providerPath, settings)
	if automatic.Code != 0 || json.Unmarshal(automatic.Data, &provider) != nil ||
		!provider.ImageAPIAutomatic || !provider.Available || provider.ImageAPIBaseURL != upstream.URL ||
		bytes.Contains(automatic.Data, []byte(key)) {
		t.Fatal("failed to activate the automatically configured gateway")
	}
	var stored model.Provider
	if err := app.DB.First(&stored, provider.ID).Error; err != nil || stored.BaseURL != "" || stored.APIKey != "" {
		t.Fatal("automatically discovered gateway details were persisted")
	}
	if result := generate(); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), png) {
		t.Fatalf("dispatch through automatically configured gateway: %d %s", result.Code, result.Body.String())
	}
}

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
