package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"image-studio/server/internal/bootstrap"
	"image-studio/server/internal/config"
)

type apiResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func newTestApp(t *testing.T) *bootstrap.App {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Server.Mode = "release"
	cfg.Generation.OpenAIAPIKey = "integration-test-key"
	cfg.Storage.Database = filepath.Join(dir, "test.db")
	cfg.Storage.Images = filepath.Join(dir, "images")

	app, err := bootstrap.NewWithConfig(cfg)
	if err != nil {
		t.Fatalf("初始化测试应用失败: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Close()
	})
	return app
}

func request(t *testing.T, app *bootstrap.App, method, path string, body any) (*httptest.ResponseRecorder, apiResponse) {
	t.Helper()
	var payload []byte
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		payload = data
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)

	var response apiResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("解析响应失败: %v, body=%s", err, recorder.Body.String())
	}
	return recorder, response
}

func TestHealth(t *testing.T) {
	app := newTestApp(t)
	recorder, response := request(t, app, http.MethodGet, "/api/health", nil)
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("健康检查失败: status=%d code=%d", recorder.Code, response.Code)
	}
}

func TestRedeemCodeFlow(t *testing.T) {
	app := newTestApp(t)
	if err := app.DB.Exec(
		`INSERT INTO redeem_codes (code, credits, created_at) VALUES ('MUSE-100', 100, '2026-01-01T00:00:00Z')`,
	).Error; err != nil {
		t.Fatalf("写入兑换码失败: %v", err)
	}

	recorder, response := request(t, app, http.MethodPost, "/api/credits/redeem", map[string]string{"code": "MUSE-100"})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("兑换失败: status=%d code=%d message=%s", recorder.Code, response.Code, response.Message)
	}

	var account struct {
		Balance int64 `json:"balance"`
	}
	if err := json.Unmarshal(response.Data, &account); err != nil {
		t.Fatalf("解析积分账户失败: %v", err)
	}
	if account.Balance != 100 {
		t.Fatalf("积分余额错误: got=%d want=100", account.Balance)
	}

	_, again := request(t, app, http.MethodPost, "/api/credits/redeem", map[string]string{"code": "MUSE-100"})
	if again.Code == 0 {
		t.Fatal("重复兑换应当失败")
	}
}

func TestCreateTaskInsufficientCredits(t *testing.T) {
	app := newTestApp(t)
	_, response := request(t, app, http.MethodPost, "/api/tasks", map[string]any{
		"model_id": -1,
		"prompt":   "霓虹魔法少女",
	})
	if response.Code != 20001 {
		t.Fatalf("积分不足时应返回 20001, got=%d message=%s", response.Code, response.Message)
	}
}
