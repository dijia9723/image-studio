package task

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	modelmodule "image-studio/server/internal/modules/model"
)

func TestTaskExchangeCapturesJSONAndMultipart(t *testing.T) {
	const token = "configured-private-key"
	var imageBuffer bytes.Buffer
	if err := png.Encode(&imageBuffer, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	encodedImage := base64.StdEncoding.EncodeToString(imageBuffer.Bytes())
	type received struct {
		contentType string
		body        []byte
	}
	captured := make(chan received, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		captured <- received{r.Header.Get("Content-Type"), body}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("upstream request missing configured authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/images/edits" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = fmt.Fprintf(w, `{"error":{"message":"invalid mask %s","code":"test_error"}}`, token)
			return
		}
		_, _ = fmt.Fprintf(w, `{"data":[{"b64_json":%q}],"usage":{"total_tokens":27}}`, encodedImage)
	}))
	defer upstream.Close()

	ctx := context.Background()
	service, runner, _ := setup(t, config.GenerationConfig{})
	engine := gin.New()
	service.Register(engine.Group("/api"), runner.dir)
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}
	mdl, err := service.models.Save(ctx, 0, modelmodule.Input{
		Name: "Exchange", Provider: modelmodule.GPTImage, RemoteModel: "test-image",
		APIKey: new(token), BaseURL: upstream.URL, SupportsEdit: true,
		Params: `{"custom_field":"custom value"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		route   string
		input   model.TaskInput
		status  string
		code    int
		content string
	}{
		{"/v1/images/generations", model.TaskInput{}, model.TaskSucceeded, http.StatusOK, "total_tokens"},
		{"/v1/images/edits", model.TaskInput{Image: imageBuffer.Bytes(), MIME: "image/png", Mask: imageBuffer.Bytes()}, model.TaskFailed, http.StatusUnprocessableEntity, "test_error"},
	} {
		t.Run(tc.route, func(t *testing.T) {
			item, err := service.Create(ctx, 0, mdl.ID, "参考图 ' $", `{"format":"png"}`, tc.input)
			if err != nil {
				t.Fatal(err)
			}
			path := fmt.Sprintf("/api/tasks/%d/exchange", item.ID)
			before := get(path)
			if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `"data":null`) {
				t.Fatalf("unrecorded exchange: %d %v", before.Code, before.Body)
			}
			if err := runner.processNext(ctx); err != nil {
				t.Fatal(err)
			}
			item, err = service.Get(ctx, item.ID)
			if err != nil || item.Status != tc.status {
				t.Fatalf("task status %s, %v", item.Status, err)
			}
			var outgoing received
			select {
			case outgoing = <-captured:
			default:
				t.Fatal("upstream did not receive the request")
			}
			result := get(path)
			var response struct{ Data exchangeDetails }
			if err := json.NewDecoder(result.Body).Decode(&response); err != nil {
				t.Fatal(err)
			}
			details := response.Data
			preview := details.RequestPreview + details.ResponsePreview
			if result.Code != http.StatusOK || details.URL != upstream.URL+tc.route || details.ResponseStatus != tc.code ||
				details.AuthHeader != "Authorization" || details.RequestContentType != outgoing.contentType ||
				!strings.Contains(details.RequestPreview, item.Prompt) || !strings.Contains(details.RequestPreview, "custom value") ||
				!strings.Contains(details.ResponsePreview, tc.content) || strings.Contains(preview, token) || strings.Contains(preview, encodedImage) {
				t.Fatalf("incorrect exchange metadata: %+v", details)
			}
			if tc.route == "/v1/images/edits" {
				if details.InlineBody != "" || !strings.Contains(details.RequestPreview, "mask.png") {
					t.Fatalf("incorrect multipart preview: %+v", details)
				}
			} else if details.InlineBody != string(outgoing.body) {
				t.Fatalf("inline request changed: %s", details.InlineBody)
			}
			file := get(path + "/request-body")
			if file.Code != http.StatusOK || !bytes.Equal(file.Body.Bytes(), outgoing.body) || !strings.Contains(file.Header().Get("Content-Disposition"), details.BodyFilename) {
				t.Fatal("downloaded request does not match the original body")
			}
			if err := service.Delete(ctx, item.ID); err != nil {
				t.Fatal(err)
			}
			if file := get(path + "/request-body"); file.Code != http.StatusNotFound {
				t.Fatalf("deleted task body is still available: %d", file.Code)
			}
		})
	}
}
