package model

func NewImportTask(projectID int64, name, timestamp string) Task {
	var charge int64
	return Task{
		ProjectID: &projectID, Type: TaskTypeImport, ModelName: "导入", CreditsCharged: &charge,
		Prompt: name, Params: "{}", Status: TaskSucceeded, Progress: 100,
		CreatedAt: timestamp, UpdatedAt: timestamp,
	}
}
