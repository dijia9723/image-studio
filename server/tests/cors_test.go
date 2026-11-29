package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCORSAllowsWailsDevOrigin(t *testing.T) {
	app := newTestApp(t)
	origin := "http://wails.localhost:9245"
	req := httptest.NewRequest(http.MethodPost, "/api/projects", strings.NewReader(`{"name":"wails"}`))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("allow-origin=%q", recorder.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestCORSRejectsRemoteOrigin(t *testing.T) {
	app := newTestApp(t)
	req := httptest.NewRequest(http.MethodPost, "/api/projects", strings.NewReader(`{"name":"remote"}`))
	req.Header.Set("Origin", "https://example.com")
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d", recorder.Code)
	}
}
