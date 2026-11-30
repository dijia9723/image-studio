package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"image-studio/server/internal/model"
	imagestore "image-studio/server/internal/modules/image"
	"image-studio/server/shared/savedialog"
)

func TestImageExportFormats(t *testing.T) {
	dir := t.TempDir()
	db, err := model.Open(filepath.Join(dir, "export.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := model.Migrate(db); err != nil {
		t.Fatal(err)
	}

	source := image.NewRGBA(image.Rect(0, 0, 12, 8))
	source.Set(0, 0, color.RGBA{R: 255, A: 128})
	var original bytes.Buffer
	if err := png.Encode(&original, source); err != nil {
		t.Fatal(err)
	}
	imagesDir := filepath.Join(dir, "images")
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(imagesDir, "sample.png")
	if err := os.WriteFile(path, original.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	record := model.Image{FileName: "sample.png", Path: path, Width: 12, Height: 8, Format: "png", CreatedAt: "2026-01-01T00:00:00Z"}
	if err := db.Create(&record).Error; err != nil {
		t.Fatal(err)
	}

	service := imagestore.NewService(db, imagesDir)
	for _, tc := range []struct{ format, ext, decoded string }{
		{"original", "png", "png"},
		{"jpg", "jpg", "jpeg"},
		{"png", "png", "png"},
		{"webp", "webp", "webp"},
	} {
		asset, err := service.Process(context.Background(), record.ID, tc.format, 85)
		if err != nil {
			t.Fatalf("%s: %v", tc.format, err)
		}
		if asset.Ext != tc.ext || len(asset.Data) == 0 {
			t.Fatalf("%s: ext=%s size=%d", tc.format, asset.Ext, len(asset.Data))
		}
		if tc.format == "original" {
			if !bytes.Equal(asset.Data, original.Bytes()) {
				t.Fatalf("original bytes changed")
			}
			continue
		}
		decoded, format, err := image.Decode(bytes.NewReader(asset.Data))
		if err != nil {
			t.Fatalf("%s decode: %v", tc.format, err)
		}
		if format != tc.decoded || decoded.Bounds().Dx() != 12 || decoded.Bounds().Dy() != 8 {
			t.Fatalf("%s: format=%s bounds=%v", tc.format, format, decoded.Bounds())
		}
	}
}

func TestImageExportEndpoint(t *testing.T) {
	app := newTestApp(t)
	imagesDir := app.Config.Storage.Images
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 6, 4))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(imagesDir, "endpoint.png")
	if err := os.WriteFile(path, encoded.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	record := model.Image{FileName: "endpoint.png", Path: path, Width: 6, Height: 4, Format: "png", CreatedAt: "2026-01-01T00:00:00Z"}
	if err := app.DB.Create(&record).Error; err != nil {
		t.Fatal(err)
	}

	download := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/images/%d/export", record.ID), strings.NewReader(`{"format":"webp","save":false}`))
	download.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, download)
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "image/webp" || recorder.Body.Len() == 0 {
		t.Fatalf("download response: status=%d type=%s size=%d", recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body.Len())
	}
	if !strings.Contains(recorder.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("missing attachment header: %s", recorder.Header().Get("Content-Disposition"))
	}

	_, saved := request(t, app, http.MethodPost, fmt.Sprintf("/api/images/%d/export", record.ID), map[string]any{"format": "jpg", "save": true})
	if saved.Code != 0 {
		t.Fatalf("save without desktop dialog: %d %s", saved.Code, saved.Message)
	}
	var result map[string]any
	if err := json.Unmarshal(saved.Data, &result); err != nil || result["unsupported"] != true {
		t.Fatalf("unexpected save result: %s", saved.Data)
	}
}

func TestEditedPreviewExport(t *testing.T) {
	app := newTestApp(t)
	path := filepath.Join(t.TempDir(), "edited")
	previous := savedialog.Pick
	t.Cleanup(func() { savedialog.Pick = previous })
	savedialog.Pick = func(name, ext string) (string, bool, error) {
		if name != "preview-编辑.webp" || ext != "webp" {
			t.Fatalf("unexpected picker defaults: %q, %q", name, ext)
		}
		return path, true, nil
	}

	for _, tc := range []struct {
		format, decoded string
		save            bool
	}{
		{"jpg", "jpeg", false},
		{"webp", "webp", true},
	} {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("image", "preview-编辑.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(part, image.NewRGBA(image.Rect(0, 0, 4, 6))); err != nil {
			t.Fatal(err)
		}
		if err := form.WriteField("format", tc.format); err != nil {
			t.Fatal(err)
		}
		if tc.save {
			if err := form.WriteField("save", "true"); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/images/export-preview", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		resp := httptest.NewRecorder()
		app.Handler().ServeHTTP(resp, req)
		if resp.Code != http.StatusOK {
			t.Fatalf("preview export: status=%d body=%s", resp.Code, resp.Body.String())
		}
		data := resp.Body.Bytes()
		if tc.save {
			data, err = os.ReadFile(path + ".webp")
			if err != nil {
				t.Fatal(err)
			}
		} else if resp.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("unexpected attachment type: %s", resp.Header().Get("Content-Type"))
		}
		decoded, format, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if format != tc.decoded || decoded.Bounds().Size() != image.Pt(4, 6) {
			t.Fatalf("preview export: format=%s bounds=%v", format, decoded.Bounds())
		}
	}

	var count int64
	if err := app.DB.Model(&model.Image{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("preview export added image records: %d, %v", count, err)
	}
}
