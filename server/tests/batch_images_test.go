package tests

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"image-studio/server/internal/bootstrap"
	"image-studio/server/internal/model"
	"image-studio/server/shared/savedialog"
)

func seedBatchImages(t *testing.T, app *bootstrap.App) ([]int64, []byte) {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 6, 4))); err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, 2)
	for index := 0; index < 2; index++ {
		file := filepath.Join(app.Config.Storage.Images, fmt.Sprintf("source-%d.png", index))
		if err := os.WriteFile(file, data.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		item := model.Image{Path: file, FileName: "same-name.png", Format: "png", Width: 6, Height: 4}
		if err := app.DB.Create(&item).Error; err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	return ids, data.Bytes()
}

func TestBatchEditRollsBackTasksAndCredits(t *testing.T) {
	app := newTestApp(t)
	ids, source := seedBatchImages(t, app)
	const redeemCode = "BATCH-EDIT"
	if err := app.DB.Create(&model.RedeemCode{Code: redeemCode, Credits: 20}).Error; err != nil {
		t.Fatal(err)
	}
	_, redeemed := request(t, app, http.MethodPost, "/api/credits/redeem", map[string]string{"code": redeemCode})
	if redeemed.Code != 0 {
		t.Fatal(redeemed.Message)
	}

	submit := func(mask []byte) apiResponse {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		imageIDs, _ := json.Marshal(ids)
		for key, value := range map[string]string{
			"image_ids": string(imageIDs), "model_id": "-1", "prompt": "Change the background", "params": "{}",
		} {
			if err := form.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
		part, err := form.CreateFormFile("mask_"+strconv.FormatInt(ids[1], 10), "mask.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(mask); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch-edit", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		recorder := httptest.NewRecorder()
		app.Handler().ServeHTTP(recorder, req)
		var result apiResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatalf("batch edit: %v, body=%s", err, recorder.Body.String())
		}
		return result
	}

	if rejected := submit([]byte("invalid mask")); rejected.Code == 0 {
		t.Fatal("batch with invalid second mask was accepted")
	}
	var taskCount int64
	if err := app.DB.Model(&model.Task{}).Count(&taskCount).Error; err != nil || taskCount != 0 {
		t.Fatalf("failed batch has %d tasks: %v", taskCount, err)
	}
	created := submit(source)
	if created.Code != 0 {
		t.Fatalf("valid batch after rollback: %s", created.Message)
	}
	var tasks []model.Task
	if err := json.Unmarshal(created.Data, &tasks); err != nil || len(tasks) != 2 {
		t.Fatalf("unexpected tasks: %s (%v)", created.Data, err)
	}
	var inputs []model.TaskInput
	if err := app.DB.Order("task_id").Find(&inputs).Error; err != nil || len(inputs) != 2 {
		t.Fatalf("unexpected task inputs: %d (%v)", len(inputs), err)
	}
	if len(inputs[0].Mask) != 0 || !bytes.Equal(inputs[1].Mask, source) || !bytes.Equal(inputs[0].Image, source) {
		t.Fatal("mask or input was assigned to the wrong task")
	}
}

func TestBatchExportZIP(t *testing.T) {
	app := newTestApp(t)
	ids, _ := seedBatchImages(t, app)
	body := fmt.Sprintf(`{"image_ids":[%d,%d],"format":"jpg"}`, ids[0], ids[1])
	req := httptest.NewRequest(http.MethodPost, "/api/images/export-batch", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("batch export: status=%d, body=%s", recorder.Code, recorder.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(recorder.Body.Bytes()), int64(recorder.Body.Len()))
	if err != nil || len(archive.File) != 2 {
		t.Fatalf("unexpected ZIP content: %v", err)
	}
	for index, file := range archive.File {
		if file.Name != fmt.Sprintf("%d-same-name.jpg", ids[index]) {
			t.Fatalf("unexpected entry name %q", file.Name)
		}
		entry, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		_, format, err := image.DecodeConfig(entry)
		entry.Close()
		if err != nil || format != "jpeg" {
			t.Fatalf("entry is not JPEG: %q (%v)", format, err)
		}
	}

	destination := filepath.Join(t.TempDir(), "my-export")
	previous := savedialog.Pick
	t.Cleanup(func() { savedialog.Pick = previous })
	savedialog.Pick = func(name, ext string) (string, bool, error) {
		if name != "image-studio-export.zip" || ext != "zip" {
			t.Fatalf("unexpected save dialog arguments: %q, %q", name, ext)
		}
		return destination, true, nil
	}
	_, result := request(t, app, http.MethodPost, "/api/images/export-batch", map[string]any{
		"image_ids": ids, "format": "original", "save": true,
	})
	if result.Code != 0 {
		t.Fatal(result.Message)
	}
	saved, err := zip.OpenReader(destination + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	defer saved.Close()
	if len(saved.File) != 2 {
		t.Fatalf("saved ZIP has %d entries", len(saved.File))
	}
}
