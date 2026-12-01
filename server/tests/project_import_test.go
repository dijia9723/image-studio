package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"image-studio/server/internal/bootstrap"
	"image-studio/server/internal/model"
)

func TestProjectImageImport(t *testing.T) {
	app := newTestApp(t)
	_, created := request(t, app, http.MethodPost, "/api/projects", map[string]string{"name": "照片"})
	var project model.Project
	if err := json.Unmarshal(created.Data, &project); err != nil || project.ID == 0 {
		t.Fatalf("create project: %s (%v)", created.Data, err)
	}
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 10, 6))); err != nil {
		t.Fatal(err)
	}

	status, result := uploadProjectImage(t, app, project.ID, "海边.png", original.Bytes(), map[string]string{"name": "目录照片"})
	if status != http.StatusOK || result.Code != 0 {
		t.Fatalf("import failed: %d %s", status, result.Message)
	}
	var imported model.Image
	if err := json.Unmarshal(result.Data, &imported); err != nil {
		t.Fatal(err)
	}
	if imported.ID == 0 || imported.TaskID == nil || imported.FileName != "海边.png" || imported.Format != "png" || imported.Width != 10 || imported.Height != 6 || imported.Size != int64(original.Len()) {
		t.Fatalf("unexpected image record: %+v", imported)
	}

	_, listed := request(t, app, http.MethodGet, fmt.Sprintf("/api/projects/%d/images", project.ID), nil)
	var images []model.Image
	if err := json.Unmarshal(listed.Data, &images); err != nil || len(images) != 1 || images[0].ID != imported.ID || images[0].Prompt != "" {
		t.Fatalf("project images: %s (%v)", listed.Data, err)
	}
	_, earlier := request(t, app, http.MethodGet, fmt.Sprintf("/api/projects/%d/images?before=%d", project.ID, imported.ID), nil)
	if err := json.Unmarshal(earlier.Data, &images); err != nil || len(images) != 0 {
		t.Fatalf("project pagination: %s (%v)", earlier.Data, err)
	}
	file := httptest.NewRecorder()
	app.Handler().ServeHTTP(file, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/images/%d/file", imported.ID), nil))
	if file.Code != http.StatusOK || file.Header().Get("Content-Type") != "image/png" || !bytes.Equal(file.Body.Bytes(), original.Bytes()) {
		t.Fatalf("stored original image unavailable: %d %s", file.Code, file.Header().Get("Content-Type"))
	}
	status, result = uploadProjectImage(t, app, project.ID, "天空.png", original.Bytes(), map[string]string{"task_id": fmt.Sprint(*imported.TaskID)})
	if status != http.StatusOK || result.Code != 0 {
		t.Fatalf("batch append failed: %d %s", status, result.Message)
	}
	var second model.Image
	if err := json.Unmarshal(result.Data, &second); err != nil || second.TaskID == nil || *second.TaskID != *imported.TaskID {
		t.Fatalf("unexpected appended image record: %s (%v)", result.Data, err)
	}
	tasks := projectTasks(t, app, project.ID)
	if len(tasks) != 1 || tasks[0].ID != *imported.TaskID || tasks[0].Type != model.TaskTypeImport ||
		tasks[0].Status != model.TaskSucceeded || tasks[0].Progress != 100 || tasks[0].ModelID != 0 ||
		tasks[0].CreditsCharged == nil || *tasks[0].CreditsCharged != 0 || tasks[0].Prompt != "目录照片" ||
		!slices.Equal(tasks[0].ImageIDs, []int64{imported.ID, second.ID}) {
		t.Fatalf("import task: %+v", tasks)
	}

	status, _ = uploadProjectImage(t, app, project.ID, "假图片.png", []byte("plain text"))
	if status != http.StatusBadRequest {
		t.Fatalf("invalid file returned %d", status)
	}
	status, _ = uploadProjectImage(t, app, project.ID+1, "海边.png", original.Bytes())
	if status != http.StatusNotFound {
		t.Fatalf("missing project returned %d", status)
	}
	other := createImportProject(t, app, "另一个项目")
	status, _ = uploadProjectImage(t, app, other.ID, "海边.png", original.Bytes(), map[string]string{"task_id": fmt.Sprint(*imported.TaskID)})
	if status != http.StatusBadRequest || len(projectTasks(t, app, other.ID)) != 0 {
		t.Fatalf("foreign task append returned %d", status)
	}
	assets, err := os.ReadDir(app.Config.Storage.Images)
	if err != nil || len(assets) != 2 {
		t.Fatalf("unexpected files after failed imports: %v (%v)", assets, err)
	}
}

func TestAddProjectImageRecordsImportTask(t *testing.T) {
	app := newTestApp(t)
	source := createImportProject(t, app, "源项目")
	target := createImportProject(t, app, "目标项目")
	const timestamp = "2026-01-01T00:00:00Z"
	generated := model.Task{ProjectID: &source.ID, Type: model.TaskTypeGeneration, ModelID: -1, Prompt: "原提示词", Status: model.TaskSucceeded, CreatedAt: timestamp, UpdatedAt: timestamp}
	asset := model.Image{TaskID: &generated.ID, FileName: "例图.png", Path: "generated.png", CreatedAt: timestamp}
	seed := func(value any) {
		if err := app.DB.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	seed(&generated)
	seed(&asset)
	add := func(projectID int64) {
		t.Helper()
		_, response := request(t, app, http.MethodPost, fmt.Sprintf("/api/projects/%d/images", projectID), map[string]int64{"image_id": asset.ID})
		if response.Code != 0 {
			t.Fatalf("add asset: %s", response.Message)
		}
	}
	add(source.ID)
	add(target.ID)
	add(target.ID)
	if tasks := projectTasks(t, app, source.ID); len(tasks) != 1 || tasks[0].ID != generated.ID || !slices.Equal(tasks[0].ImageIDs, []int64{asset.ID}) {
		t.Fatalf("source task was changed: %+v", tasks)
	}
	tasks := projectTasks(t, app, target.ID)
	if len(tasks) != 1 || tasks[0].Type != model.TaskTypeImport || !slices.Equal(tasks[0].ImageIDs, []int64{asset.ID}) {
		t.Fatalf("target should have exactly one imported task: %+v", tasks)
	}
	_, listed := request(t, app, http.MethodGet, fmt.Sprintf("/api/images?task_id=%d", tasks[0].ID), nil)
	var images []model.Image
	if err := json.Unmarshal(listed.Data, &images); err != nil || len(images) != 1 || images[0].TaskID == nil || *images[0].TaskID != generated.ID {
		t.Fatalf("linked image lost its original task: %s (%v)", listed.Data, err)
	}
	_, deleted := request(t, app, http.MethodDelete, fmt.Sprintf("/api/tasks/%d", tasks[0].ID), nil)
	if deleted.Code != 0 {
		t.Fatalf("delete import task: %s", deleted.Message)
	}
	_, listed = request(t, app, http.MethodGet, fmt.Sprintf("/api/projects/%d/images", target.ID), nil)
	if err := json.Unmarshal(listed.Data, &images); err != nil || len(images) != 1 || images[0].ID != asset.ID {
		t.Fatalf("deleting task should retain the project's asset: %s (%v)", listed.Data, err)
	}
	if err := model.Migrate(app.DB); err != nil {
		t.Fatal(err)
	}
	if tasks := projectTasks(t, app, target.ID); len(tasks) != 0 {
		t.Fatalf("migration restored a deleted task: %+v", tasks)
	}
	add(target.ID)
	_, removed := request(t, app, http.MethodDelete, fmt.Sprintf("/api/projects/%d/images/%d", target.ID, asset.ID), nil)
	if removed.Code != 0 {
		t.Fatalf("remove linked image: %s", removed.Message)
	}
	if tasks := projectTasks(t, app, target.ID); len(tasks) != 1 || len(tasks[0].ImageIDs) != 0 {
		t.Fatalf("removed image is still a target task result: %+v", tasks)
	}
	if tasks := projectTasks(t, app, source.ID); len(tasks) != 1 || !slices.Equal(tasks[0].ImageIDs, []int64{asset.ID}) {
		t.Fatalf("removed image lost its original task: %+v", tasks)
	}
}

func TestPasteImageIntoGenerationTask(t *testing.T) {
	app := newTestApp(t)
	project := createImportProject(t, app, "创作")
	other := createImportProject(t, app, "其他项目")
	task := model.Task{ProjectID: &project.ID, Type: model.TaskTypeGeneration, Prompt: "生成中的任务", Status: model.TaskRunning}
	if err := app.DB.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 10, 6))); err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{"task_id": fmt.Sprint(task.ID)}
	status, pasted := uploadProjectImage(t, app, project.ID, "clipboard.png", pngData.Bytes(), fields)
	var asset model.Image
	if err := json.Unmarshal(pasted.Data, &asset); status != http.StatusOK || err != nil || asset.ID == 0 || asset.TaskID != nil {
		t.Fatalf("paste image: %d %s (%v)", status, pasted.Data, err)
	}
	tasks := projectTasks(t, app, project.ID)
	if len(tasks) != 1 || tasks[0].ID != task.ID || tasks[0].Status != model.TaskRunning || !slices.Equal(tasks[0].ImageIDs, []int64{asset.ID}) {
		t.Fatalf("paste should append to the existing task: %+v", tasks)
	}
	status, _ = uploadProjectImage(t, app, other.ID, "clipboard.png", pngData.Bytes(), fields)
	if status != http.StatusBadRequest {
		t.Fatalf("foreign task paste returned %d", status)
	}
	_, removed := request(t, app, http.MethodDelete, fmt.Sprintf("/api/projects/%d/images/%d", project.ID, asset.ID), nil)
	if removed.Code != 0 || len(projectTasks(t, app, project.ID)[0].ImageIDs) != 0 {
		t.Fatalf("removing pasted image from the project did not unlink it: %s", removed.Message)
	}
}

func TestMigrateLegacyProjectImports(t *testing.T) {
	app := newTestApp(t)
	source := createImportProject(t, app, "源项目")
	target := createImportProject(t, app, "旧导入项目")
	const timestamp = "2026-01-01T00:00:00Z"
	generated := model.Task{ProjectID: &source.ID, ModelID: -1, Prompt: "已有任务", Status: model.TaskSucceeded, CreatedAt: timestamp, UpdatedAt: timestamp}
	linked := model.Image{TaskID: &generated.ID, FileName: "收藏.png", Path: "generated.png", CreatedAt: timestamp}
	imported := model.Image{FileName: "旧照片.png", Path: `assets\import-1234.png`, CreatedAt: timestamp}
	pinned := model.Image{FileName: "保留.png", Path: "generated-pinned.png", CreatedAt: timestamp}
	for _, value := range []any{&generated, &linked, &imported, &pinned} {
		if err := app.DB.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	links := []model.ProjectImage{
		{ProjectID: target.ID, ImageID: linked.ID, CreatedAt: timestamp},
		{ProjectID: target.ID, ImageID: imported.ID, CreatedAt: timestamp},
		{ProjectID: target.ID, ImageID: pinned.ID, CreatedAt: timestamp},
		{ProjectID: source.ID, ImageID: linked.ID, CreatedAt: timestamp},
	}
	if err := app.DB.Create(&links).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Exec("DELETE FROM data_migrations WHERE name = 'import-tasks'").Error; err != nil {
		t.Fatal(err)
	}
	if err := model.Migrate(app.DB); err != nil {
		t.Fatal(err)
	}
	if err := model.Migrate(app.DB); err != nil {
		t.Fatal(err)
	}
	if tasks := projectTasks(t, app, target.ID); len(tasks) != 1 || tasks[0].Type != model.TaskTypeImport || !slices.Equal(tasks[0].ImageIDs, []int64{linked.ID, imported.ID}) {
		t.Fatalf("legacy asset import task: %+v", tasks)
	}
	if tasks := projectTasks(t, app, source.ID); len(tasks) != 1 || tasks[0].Type != model.TaskTypeGeneration || !slices.Equal(tasks[0].ImageIDs, []int64{linked.ID}) {
		t.Fatalf("legacy source tasks changed: %+v", tasks)
	}
}

func createImportProject(t *testing.T, app *bootstrap.App, name string) model.Project {
	t.Helper()
	_, created := request(t, app, http.MethodPost, "/api/projects", map[string]string{"name": name})
	var project model.Project
	if err := json.Unmarshal(created.Data, &project); err != nil || project.ID == 0 {
		t.Fatalf("create project: %s (%v)", created.Data, err)
	}
	return project
}

func projectTasks(t *testing.T, app *bootstrap.App, projectID int64) []model.Task {
	t.Helper()
	_, listed := request(t, app, http.MethodGet, fmt.Sprintf("/api/tasks?project_id=%d", projectID), nil)
	var tasks []model.Task
	if err := json.Unmarshal(listed.Data, &tasks); err != nil || listed.Code != 0 {
		t.Fatalf("project tasks: %s %s (%v)", listed.Message, listed.Data, err)
	}
	return tasks
}

func uploadProjectImage(t *testing.T, app *bootstrap.App, projectID int64, filename string, data []byte, fields ...map[string]string) (int, apiResponse) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("image", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	for _, values := range fields {
		for key, value := range values {
			if err := form.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/images/import", projectID), &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)
	var result apiResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("parse upload response: %s (%v)", recorder.Body, err)
	}
	return recorder.Code, result
}
