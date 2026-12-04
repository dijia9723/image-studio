package task

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/credit"
	modelmodule "image-studio/server/internal/modules/model"
)

func setup(t *testing.T, generation config.GenerationConfig) (*Service, *Runner, *credit.Service) {
	t.Helper()
	dir := t.TempDir()
	db, err := model.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	if err := model.Migrate(db); err != nil {
		t.Fatal(err)
	}
	models := modelmodule.NewService(db, generation)
	return NewService(db, models), NewRunner(db, dir, models, slog.Default(), generation), credit.NewService(db)
}

func runNextTask(t *testing.T, ctx context.Context, runner *Runner) {
	t.Helper()
	item, err := runner.claimNext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.process(ctx, item); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerConcurrentQueue(t *testing.T) {
	const taskCount = 8
	const concurrency = 5
	started := make(chan int, taskCount)
	release := make([]chan struct{}, taskCount)
	for i := range release {
		release[i] = make(chan struct{})
	}
	output := testAnimation(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Prompt string }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		index, err := strconv.Atoi(payload.Prompt)
		if err != nil || index < 0 || index >= taskCount {
			t.Errorf("unexpected prompt %q", payload.Prompt)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case started <- index:
		case <-r.Context().Done():
			return
		}
		select {
		case <-release[index]:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": output}}})
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(upstream.Close)
	service, runner, _ := setup(t, config.GenerationConfig{})
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	mdl, err := service.models.Save(ctx, 0, modelmodule.Input{
		Name: "Queue test", RemoteModel: "queue-model", Provider: modelmodule.GPTImage,
		BaseURL: upstream.URL + "/v1/images/generations", SupportsGIF: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var ids [taskCount]int64
	for i := range ids {
		item, err := service.Create(ctx, 0, mdl.ID, strconv.Itoa(i), `{"format":"gif"}`, model.TaskInput{})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = item.ID
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		runner.Run(ctx)
	}()
	defer func() {
		cancel()
		<-stopped
	}()

	next := func() int {
		t.Helper()
		select {
		case index := <-started:
			return index
		case <-ctx.Done():
			t.Fatal("timed out waiting for the next upstream request")
			return -1
		}
	}
	seen := make(map[int]bool)
	for range concurrency {
		index := next()
		if index >= concurrency || seen[index] {
			t.Fatalf("first five requests included unexpected task %d", index)
		}
		seen[index] = true
	}
	for i, id := range ids {
		want := model.TaskQueued
		if i < concurrency {
			want = model.TaskRunning
		}
		item, err := service.Get(ctx, id)
		if err != nil || item.Status != want {
			t.Fatalf("task %d: status=%q, want %q, error=%v", i, item.Status, want, err)
		}
	}

	close(release[0])
	if index := next(); index != 5 {
		t.Fatalf("expected task 5 after a slot freed, got %d", index)
	}
	if err := service.Cancel(ctx, ids[6]); err != nil {
		t.Fatal(err)
	}
	close(release[1])
	if index := next(); index != 7 {
		t.Fatalf("expected task 7 after canceling task 6, got %d", index)
	}
	for _, index := range []int{2, 3, 4, 5, 7} {
		close(release[index])
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		allDone := true
		for i, id := range ids {
			item, err := service.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if i == 6 {
				if item.Status != model.TaskCanceled {
					t.Fatalf("canceled task has status %q", item.Status)
				}
				continue
			}
			allDone = allDone && item.Status == model.TaskSucceeded && len(item.ImageIDs) == 1
		}
		if allDone {
			return
		}
		select {
		case index := <-started:
			t.Fatalf("unexpected extra upstream request for task %d", index)
		case <-ctx.Done():
			t.Fatal("timed out waiting for tasks to finish")
		case <-ticker.C:
		}
	}
}

func testAnimation(t *testing.T) []byte {
	t.Helper()
	var animation bytes.Buffer
	palette := color.Palette{color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 16, 16), palette)
	second := image.NewPaletted(first.Bounds(), palette)
	second.SetColorIndex(0, 0, 1)
	if err := gif.EncodeAll(&animation, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{12, 12}}); err != nil {
		t.Fatal(err)
	}
	return animation.Bytes()
}

func TestCustomGIFAndBuiltinRefund(t *testing.T) {
	animation := testAnimation(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/generations" {
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") == "Bearer managed-key" {
			http.Error(w, `{"error":{"message":"denied managed-key"}}`, http.StatusForbidden)
			return
		}
		var p map[string]any
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
			return
		}
		for field, want := range map[string]any{"model": "custom-animation", "output_format": "gif", "n": float64(2), "frame_count": float64(2), "frame_duration_ms": float64(120), "purpose": "draft"} {
			if p[field] != want {
				t.Errorf("%s=%v, want %v", field, p[field], want)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": animation}, {"b64_json": animation}}})
	}))
	defer upstream.Close()
	ctx := context.Background()
	service, runner, credits := setup(t, config.GenerationConfig{CostPerImage: 7, OpenAIBaseURL: upstream.URL, OpenAIAPIKey: "managed-key"})
	mdl, err := service.models.Save(ctx, 0, modelmodule.Input{Name: "Animated", RemoteModel: "custom-animation", Provider: modelmodule.GPTImage, BaseURL: upstream.URL + "/v1/images/generations", SupportsGIF: true, Params: `{"purpose":"draft"}`})
	if err != nil {
		t.Fatal(err)
	}
	item, err := service.Create(ctx, 0, mdl.ID, "animation", `{"format":"gif","size":"auto","count":2,"frame_count":2,"frame_duration_ms":120}`, model.TaskInput{})
	if err != nil || item.CreditsCharged == nil || *item.CreditsCharged != 0 {
		t.Fatalf("custom submit %+v, %v", item, err)
	}
	runNextTask(t, ctx, runner)
	item, err = service.Get(ctx, item.ID)
	if err != nil || item.Status != model.TaskSucceeded || len(item.ImageIDs) != 2 {
		t.Fatalf("custom result %+v, %v", item, err)
	}
	for _, id := range item.ImageIDs {
		var result model.Image
		if err := service.db.First(&result, id).Error; err != nil {
			t.Fatal(err)
		}
		binary, err := os.ReadFile(result.Path)
		if err != nil || result.Format != "gif" || !bytes.Equal(binary, animation) {
			t.Fatalf("animation changed: %+v, %v", result, err)
		}
	}
	logs, err := credits.Logs(ctx, 20)
	if err != nil || len(logs) != 0 {
		t.Fatalf("custom credit logs = %v, %v", logs, err)
	}

	if err := credits.Add(ctx, 20, "operator"); err != nil {
		t.Fatal(err)
	}
	built, err := service.Create(ctx, 0, -1, "image", `{"count":2}`, model.TaskInput{})
	if err != nil || built.CreditsCharged == nil || *built.CreditsCharged != 14 {
		t.Fatalf("built-in submit: %+v, %v", built, err)
	}
	account, _ := credits.Balance(ctx)
	if account.Balance != 6 {
		t.Fatalf("expected precharge, got %d", account.Balance)
	}
	runNextTask(t, ctx, runner)
	failed, err := service.Get(ctx, built.ID)
	if err != nil || failed.Status != model.TaskFailed || failed.Error != "上游 HTTP 403 denied [已隐藏]" {
		t.Fatalf("failed built-in: %+v, %v", failed, err)
	}
	account, _ = credits.Balance(ctx)
	if account.Balance != 20 {
		t.Fatalf("expected refund, got %d", account.Balance)
	}
	retry, err := service.Retry(ctx, built.ID)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := service.Cancel(ctx, retry.ID); err != nil {
			t.Fatal(err)
		}
	}
	account, _ = credits.Balance(ctx)
	if account.Balance != 20 {
		t.Fatalf("expected a single cancellation refund, got %d", account.Balance)
	}
}

func TestGIFEditKeepsActualOutputFormats(t *testing.T) {
	const gateway = "http://cn.iotwq.top/v1"
	const params = `{"format":"gif","size":"auto","count":1,"frame_count":2,"frame_duration_ms":120}`
	source := image.NewRGBA(image.Rect(0, 0, 16, 16))
	var pngPhoto, jpegPhoto bytes.Buffer
	if err := png.Encode(&pngPhoto, source); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegPhoto, source, nil); err != nil {
		t.Fatal(err)
	}
	outputs := []struct {
		format string
		data   []byte
	}{
		{"gif", testAnimation(t)},
		{"png", pngPhoto.Bytes()},
		{"jpg", jpegPhoto.Bytes()},
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "cn.iotwq.top" || r.URL.Path != "/v1/images/edits" {
			t.Errorf("unexpected upstream %s%s", r.Host, r.URL.Path)
		}
		for field, want := range map[string]string{"output_format": "gif", "n": "1", "frame_count": "2", "frame_duration_ms": "120"} {
			if got := r.FormValue(field); got != want {
				t.Errorf("%s=%q, want %q", field, got, want)
			}
		}
		part, _, err := r.FormFile("image")
		if err != nil {
			t.Error(err)
			return
		}
		defer part.Close()
		if data, err := io.ReadAll(part); err != nil || !bytes.Equal(data, pngPhoto.Bytes()) {
			t.Errorf("reference image changed: %v", err)
		}
		var data []map[string][]byte
		for _, output := range outputs {
			data = append(data, map[string][]byte{"b64_json": output.data})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer upstream.Close()

	ctx := context.Background()
	service, runner, _ := setup(t, config.GenerationConfig{OpenAIBaseURL: gateway, OpenAIAPIKey: "gateway-key"})
	proxyURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	t.Cleanup(transport.CloseIdleConnections)
	runner.client.Transport = transport

	provider, err := service.models.SaveProvider(ctx, 0, modelmodule.ProviderInput{Name: "Images", Protocol: modelmodule.GPTImage, BaseURL: gateway})
	if err != nil {
		t.Fatal(err)
	}
	input := model.TaskInput{Image: pngPhoto.Bytes(), MIME: "image/png"}
	for _, remote := range []string{"gpt-image-2.6-sunburst", "gpt-image-2.6-flare"} {
		t.Run(remote, func(t *testing.T) {
			modelInput := modelmodule.Input{Name: remote, RemoteModel: remote, ProviderID: &provider.ID, SupportsEdit: true, SupportsGIF: true}
			mdl, err := service.models.Save(ctx, 0, modelInput)
			if err != nil || !mdl.SupportsGIF {
				t.Fatalf("gateway capability: %+v, %v", mdl, err)
			}
			item, err := service.Create(ctx, 0, mdl.ID, "animation", params, input)
			if err != nil {
				t.Fatal(err)
			}
			runNextTask(t, ctx, runner)
			item, err = service.Get(ctx, item.ID)
			if err != nil || item.Status != model.TaskSucceeded || len(item.ImageIDs) != len(outputs) {
				t.Fatalf("GIF edit did not keep all returned images: %+v, %v", item, err)
			}
			for i, id := range item.ImageIDs {
				want := outputs[i]
				var result model.Image
				if err := service.db.First(&result, id).Error; err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(result.Path)
				if err != nil || result.Format != want.format || filepath.Ext(result.FileName) != "."+want.format || !bytes.Equal(data, want.data) {
					t.Fatalf("original %s not preserved: %+v, %v", want.format, result, err)
				}
			}
		})
	}
}

func TestSeedreamEditParameterFallback(t *testing.T) {
	const prompt = "brighten the image"
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, provider, code, param, params string
		attempts                            int32
		ok                                  bool
	}{
		{"generic parameter error", modelmodule.Compatible, "invalid_parameter", "", `{"size":"2304x4096"}`, 2, true},
		{"explicit size error", modelmodule.GPTImage, "invalid_parameter", "size", `{"size":"2304x4096","quality":"auto","format":"png"}`, 2, true},
		{"retry also rejected", modelmodule.Compatible, "invalid_parameter", "", `{"size":"2304x4096"}`, 2, false},
		{"no optional fields", modelmodule.Compatible, "invalid_parameter", "", `{}`, 1, false},
		{"invalid image", modelmodule.Compatible, "invalid_parameter", "image", `{"size":"2304x4096"}`, 1, false},
		{"moderation rejected", modelmodule.GPTImage, "content_policy_violation", "", `{"size":"2304x4096","moderation":"auto"}`, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempt := calls.Add(1)
				if r.URL.Path != "/v1/images/edits" || r.FormValue("model") != "seedream-5.0-lite-x" || r.FormValue("prompt") != prompt || r.FormValue("n") != "1" {
					t.Error("edit request lost required parameters")
				}
				if part, _, err := r.FormFile("image"); err != nil {
					t.Error(err)
				} else {
					data, err := io.ReadAll(part)
					_ = part.Close()
					if err != nil || !bytes.Equal(data, photo.Bytes()) {
						t.Error("reference image changed")
					}
				}
				if attempt == 1 && tc.params != `{}` && r.FormValue("size") != "2304x4096" {
					t.Error("first attempt omitted the requested size")
				}
				if attempt > 1 {
					if _, ok := r.MultipartForm.Value["size"]; ok {
						t.Error("fallback still specified a size")
					}
					if tc.param == "size" && (r.FormValue("output_format") != "png" || r.FormValue("quality") != "auto") {
						t.Error("fallback changed unrelated parameters")
					}
					if tc.ok {
						_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": photo.Bytes()}}})
						return
					}
				}
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": tc.code, "param": tc.param, "message": fmt.Sprint("attempt ", attempt)}})
			}))
			defer upstream.Close()
			service, runner, _ := setup(t, config.GenerationConfig{})
			ctx := t.Context()
			mdl, err := service.models.Save(ctx, 0, modelmodule.Input{
				Name: "Seedream Lite X", RemoteModel: "seedream-5.0-lite-x", Provider: tc.provider,
				BaseURL: upstream.URL, SupportsEdit: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			item, err := service.Create(ctx, 0, mdl.ID, prompt, tc.params, model.TaskInput{Image: photo.Bytes(), MIME: "image/png"})
			if err != nil {
				t.Fatal(err)
			}
			runNextTask(t, ctx, runner)
			item, err = service.Get(ctx, item.ID)
			if err != nil || calls.Load() != tc.attempts {
				t.Fatalf("got %d attempts and error %v; want %d attempts", calls.Load(), err, tc.attempts)
			}
			var exchange model.TaskExchange
			if err := runner.db.First(&exchange, "task_id = ?", item.ID).Error; err != nil {
				t.Fatal(err)
			}
			if tc.attempts > 1 && strings.Contains(exchange.RequestPreview, `"name": "size"`) {
				t.Fatal("diagnostics still show the original request")
			}
			if tc.ok {
				if item.Status != model.TaskSucceeded || len(item.ImageIDs) != 1 || exchange.ResponseStatus != http.StatusOK {
					t.Fatalf("fallback did not succeed: %s %q (HTTP %d)", item.Status, item.Error, exchange.ResponseStatus)
				}
			} else if item.Status != model.TaskFailed || item.Error != fmt.Sprintf("上游 HTTP 400 attempt %d", tc.attempts) || exchange.ResponseStatus != http.StatusBadRequest {
				t.Fatalf("last error not preserved: %s %q (HTTP %d)", item.Status, item.Error, exchange.ResponseStatus)
			}
		})
	}
}

func TestCustomImageEditing(t *testing.T) {
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{modelmodule.Compatible, modelmodule.Gemini} {
		t.Run(provider, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch provider {
				case modelmodule.Compatible:
					if r.URL.Path != "/proxy/v1/images/edits" {
						t.Errorf("route %s", r.URL.Path)
					}
					for _, field := range []string{"image", "mask"} {
						part, header, err := r.FormFile(field)
						if err != nil {
							t.Error(err)
							return
						}
						if header.Header.Get("Content-Type") != "image/png" {
							t.Errorf("incorrect MIME for %s", field)
						}
						binary, err := io.ReadAll(part)
						_ = part.Close()
						if err != nil || !bytes.Equal(binary, photo.Bytes()) {
							t.Errorf("wrong %s", field)
						}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": photo.Bytes()}}})
				case modelmodule.Gemini:
					if r.URL.Path != "/v1beta/models/demo-image:generateContent" {
						t.Errorf("unexpected Gemini route %s", r.URL.Path)
					}
					if r.Header.Get("x-goog-api-key") != "my-gemini-key" {
						t.Error("no Gemini credential")
					}
					var request struct {
						Contents []struct {
							Parts []struct {
								Text       string
								InlineData struct{ Data []byte }
							}
						}
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
						t.Error(err)
						return
					}
					if len(request.Contents) != 1 || len(request.Contents[0].Parts) != 2 || !bytes.Equal(request.Contents[0].Parts[1].InlineData.Data, photo.Bytes()) {
						t.Error("Gemini edit did not send input image")
					}
					data, _ := json.Marshal(photo.Bytes())
					_, _ = fmt.Fprintf(w, `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":%s}}]}}]}`, data)
				}
			}))
			defer upstream.Close()
			ctx := context.Background()
			service, runner, _ := setup(t, config.GenerationConfig{})
			key := "my-gemini-key"
			base := upstream.URL
			input := model.TaskInput{Image: photo.Bytes(), MIME: "image/png"}
			if provider == modelmodule.Compatible {
				base += "/proxy/v1"
				input.Mask = photo.Bytes()
			}
			current, err := service.models.Save(ctx, 0, modelmodule.Input{Name: "Editor", Provider: provider, BaseURL: base, APIKey: &key, RemoteModel: "demo-image", SupportsEdit: true})
			if err != nil {
				t.Fatal(err)
			}
			task, err := service.Create(ctx, 0, current.ID, "make it brighter", "", input)
			if err != nil {
				t.Fatal(err)
			}
			runNextTask(t, ctx, runner)
			task, err = service.Get(ctx, task.ID)
			if err != nil || task.Status != model.TaskSucceeded {
				t.Fatalf("%+v, %v", task, err)
			}
		})
	}
}

func TestAutomaticCodexGatewayImageEditing(t *testing.T) {
	var photo, reference bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&reference, image.NewRGBA(image.Rect(0, 0, 5, 4)), nil); err != nil {
		t.Fatal(err)
	}
	imageURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(photo.Bytes())
	referenceURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(reference.Bytes())
	const variant = "gpt-image-2.6-sunburst"
	const key = "test-codex-gateway-key"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/edits" || r.Header.Get("Content-Type") != "application/json" ||
			r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("expected a JSON edit request to the authenticated Codex gateway")
			http.Error(w, "invalid image request", http.StatusBadRequest)
			return
		}
		type imageRef struct {
			URL string `json:"image_url"`
		}
		var request struct {
			Model  string
			Size   string
			N      int
			Images []imageRef
			Mask   imageRef
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if request.Model != variant || request.Size != "2304x4096" || request.N != 1 ||
			len(request.Images) != 2 || request.Images[0].URL != imageURL || request.Images[1].URL != referenceURL || request.Mask.URL != imageURL {
			t.Error("edit request did not preserve the model, parameters, reference order and mask")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": photo.Bytes()}}})
	}))
	defer upstream.Close()

	home := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
	t.Setenv("IMAGE_STUDIO_CODEX_BIN", executable)
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("openai_base_url = "+strconv.Quote(upstream.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"`+key+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	service, runner, _ := setup(t, config.GenerationConfig{})
	service.models.SetCodexBaseURL("http://127.0.0.1:19723/v1")
	provider, err := service.models.SaveProvider(ctx, 0, modelmodule.ProviderInput{Name: "Local Codex", Protocol: modelmodule.Codex})
	if err != nil {
		t.Fatal(err)
	}
	mdl, err := service.models.Save(ctx, 0, modelmodule.Input{
		ProviderID: &provider.ID, Name: "Sunburst", RemoteModel: variant, SupportsEdit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	task, err := service.Create(ctx, 0, mdl.ID, "edit the image", `{"size":"2304x4096","format":"png"}`, model.TaskInput{
		Image: photo.Bytes(), MIME: "image/png", Mask: photo.Bytes(),
		AdditionalImages: []model.TaskReferenceImage{{Data: reference.Bytes(), MIME: "image/jpeg"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	runNextTask(t, ctx, runner)
	task, err = service.Get(ctx, task.ID)
	if err != nil || task.Status != model.TaskSucceeded {
		t.Fatalf("Codex gateway edit result: %+v, %v", task, err)
	}
	var exchange model.TaskExchange
	if err := runner.db.Where("task_id = ?", task.ID).First(&exchange).Error; err != nil {
		t.Fatal(err)
	}
	if exchange.RequestContentType != "application/json" ||
		strings.Contains(exchange.RequestPreview, imageURL) || strings.Contains(exchange.RequestPreview, referenceURL) ||
		strings.Count(exchange.RequestPreview, "[图片 Base64 已省略]") != 3 {
		t.Fatal("JSON edit diagnostics did not redact inline image data")
	}
}
