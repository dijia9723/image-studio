package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/credit"
	modelmodule "image-studio/server/internal/modules/model"
)

var (
	ErrModelNotFound = errors.New("model not found")
	ErrTaskActive    = errors.New("task is active")
	ErrInvalidTask   = errors.New("invalid task")
)

type Service struct {
	db     *gorm.DB
	models *modelmodule.Service
}

func NewService(db *gorm.DB, models *modelmodule.Service) *Service {
	return &Service{db: db, models: models}
}

func (s *Service) List(ctx context.Context, status string, before, projectID int64, limit int) ([]model.Task, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	tasks := make([]model.Task, 0)
	db := s.db.WithContext(ctx)
	query := db.Order("id DESC").Limit(limit)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if before > 0 {
		query = query.Where("id < ?", before)
	}
	if projectID > 0 {
		query = query.Where("project_id = ?", projectID)
	}
	if err := query.Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, fillResults(db, tasks)
}

func (s *Service) Get(ctx context.Context, id int64) (model.Task, error) {
	tasks := make([]model.Task, 1)
	db := s.db.WithContext(ctx)
	if err := db.First(&tasks[0], id).Error; err != nil {
		return tasks[0], err
	}
	err := fillResults(db, tasks)
	return tasks[0], err
}

func fillResults(db *gorm.DB, tasks []model.Task) error {
	if len(tasks) == 0 {
		return nil
	}
	positions := make(map[int64]int, len(tasks))
	ids := make([]int64, 0, len(tasks))
	for i := range tasks {
		positions[tasks[i].ID] = i
		ids = append(ids, tasks[i].ID)
		tasks[i].ImageIDs = []int64{}
	}
	var results []model.TaskImage
	if err := db.Raw(`SELECT task_id, id AS image_id FROM images WHERE task_id IN ?
		UNION SELECT task_id, image_id FROM task_images WHERE task_id IN ? ORDER BY image_id`, ids, ids).
		Scan(&results).Error; err != nil {
		return err
	}
	for _, item := range results {
		task := &tasks[positions[item.TaskID]]
		task.ImageIDs = append(task.ImageIDs, item.ImageID)
	}
	for i := range tasks {
		if len(tasks[i].ImageIDs) > 0 {
			tasks[i].ImageID = &tasks[i].ImageIDs[0]
		} else if tasks[i].ImageID != nil {
			tasks[i].ImageIDs = append(tasks[i].ImageIDs, *tasks[i].ImageID)
		}
	}
	return nil
}

func (s *Service) Create(ctx context.Context, projectID, modelID int64, prompt, raw string, input model.TaskInput) (model.Task, error) {
	var item model.Task
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		item, err = s.createTx(tx, projectID, modelID, prompt, raw, input)
		return err
	})
	return item, err
}

func (s *Service) createTx(tx *gorm.DB, projectID, modelID int64, prompt, raw string, input model.TaskInput) (model.Task, error) {
	var item model.Task
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > 32000 || len(raw) > 64<<10 {
		return item, invalid("请填写 1–32000 字的提示词并检查参数")
	}
	if projectID > 0 {
		var count int64
		if err := tx.Model(&model.Project{}).Where("id = ?", projectID).Count(&count).Error; err != nil {
			return item, err
		}
		if count == 0 {
			return item, invalid("项目不存在")
		}
	}
	mdl, err := s.models.Get(tx, modelID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return item, ErrModelNotFound
	}
	if err != nil {
		return item, err
	}
	if !mdl.Available {
		if mdl.Provider == modelmodule.Codex {
			return item, invalid("本地 Codex 服务不可用，请在模型管理检查配置")
		}
		return item, invalid("请先在模型管理配置可用的 Base URL 与凭证")
	}
	p, err := parseParams(raw, mdl, input)
	if err != nil {
		return item, err
	}
	if len(input.Mask) > 0 && mdl.Provider == modelmodule.Gemini {
		return item, invalid("Gemini 编辑请用提示词描述修改区域")
	}
	encoded, err := json.Marshal(p)
	if err != nil {
		return item, err
	}
	cost := mdl.CreditCost * int64(p.Count)
	now := time.Now().Format(time.RFC3339Nano)
	var projectRef *int64
	if projectID > 0 {
		projectRef = &projectID
	}
	item = model.Task{
		ProjectID: projectRef, Type: model.TaskTypeGeneration, ModelID: modelID, ModelName: mdl.Name, CreditsCharged: &cost, Prompt: prompt, Params: string(encoded),
		Status: model.TaskQueued, ImageIDs: []int64{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := tx.Create(&item).Error; err != nil {
		return item, err
	}
	if projectRef != nil {
		if err := tx.Model(&model.Project{}).Where("id = ?", *projectRef).Update("updated_at", now).Error; err != nil {
			return item, err
		}
	}
	if err := credit.DeductTx(tx, cost, fmt.Sprintf("任务 #%d 预扣积分", item.ID)); err != nil {
		return item, err
	}
	if len(input.Image) > 0 {
		input.TaskID = item.ID
		if err := tx.Create(&input).Error; err != nil {
			return item, err
		}
	}
	return item, nil
}

func (s *Service) Retry(ctx context.Context, id int64) (model.Task, error) {
	var item model.Task
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var original model.Task
		if err := tx.First(&original, id).Error; err != nil {
			return err
		}
		if original.Status != model.TaskFailed && original.Status != model.TaskCanceled {
			return invalid("仅失败或已取消的任务可以重试")
		}
		var input model.TaskInput
		if err := tx.First(&input, "task_id = ?", id).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var projectID int64
		if original.ProjectID != nil {
			projectID = *original.ProjectID
		}
		var err error
		item, err = s.createTx(tx, projectID, original.ModelID, original.Prompt, original.Params, input)
		return err
	})
	return item, err
}

func (s *Service) Cancel(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item model.Task
		if err := tx.First(&item, id).Error; err != nil {
			return err
		}
		if item.Status == model.TaskCanceled {
			return nil
		}
		if item.Status != model.TaskQueued {
			return invalid("仅排队中的任务可以取消")
		}
		return finishWithoutResult(tx, item, model.TaskCanceled, "")
	})
}

func finishWithoutResult(tx *gorm.DB, item model.Task, status, message string) error {
	result := tx.Model(&model.Task{}).Where("id = ? AND status = ?", item.ID, item.Status).
		Updates(map[string]any{"status": status, "error": message, "updated_at": time.Now().Format(time.RFC3339Nano)})
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	if item.CreditsCharged == nil {
		return nil
	}
	return credit.AddTx(tx, *item.CreditsCharged, fmt.Sprintf("任务 #%d 退还积分", item.ID))
}

// Recover 避免重启时再次发送已提交给上游的请求。
func (s *Service) Recover(ctx context.Context) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tasks []model.Task
		if err := tx.Where("status = ? OR (status = ? AND credits_charged IS NULL)", model.TaskRunning, model.TaskQueued).
			Find(&tasks).Error; err != nil {
			return err
		}
		for _, item := range tasks {
			message := "工作台重启，任务已中断，可手动重试"
			if item.CreditsCharged == nil {
				var candidates int64
				if err := tx.Model(&model.Task{}).Where("created_at = ? AND credits_charged IS NULL", item.CreatedAt).Count(&candidates).Error; err != nil {
					return err
				}
				var logs []model.CreditLog
				if err := tx.Where("created_at = ? AND reason = ? AND change < 0", item.CreatedAt, "生成图片任务").Limit(2).Find(&logs).Error; err != nil {
					return err
				}
				if candidates == 1 && len(logs) == 1 {
					amount := -logs[0].Change
					item.CreditsCharged = &amount
					if err := tx.Model(&model.Task{}).Where("id = ?", item.ID).Update("credits_charged", amount).Error; err != nil {
						return err
					}
				} else {
					message = "旧版任务已中断，无法从旧积分流水确认原扣费"
				}
			}
			if err := finishWithoutResult(tx, item, model.TaskFailed, message); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item model.Task
		if err := tx.First(&item, id).Error; err != nil {
			return err
		}
		if item.Status == model.TaskQueued || item.Status == model.TaskRunning {
			return ErrTaskActive
		}
		// 删除任务记录时把生成结果固定到项目，避免素材从项目中消失。
		if item.ProjectID != nil {
			var imageIDs []int64
			if err := tx.Model(&model.Image{}).Where("task_id = ?", id).Pluck("id", &imageIDs).Error; err != nil {
				return err
			}
			now := time.Now().Format(time.RFC3339)
			for _, imageID := range imageIDs {
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
					Create(&model.ProjectImage{ProjectID: *item.ProjectID, ImageID: imageID, CreatedAt: now}).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Model(&model.Image{}).Where("task_id = ?", id).Update("task_id", nil).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.TaskImage{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.TaskInput{}, "task_id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.TaskExchange{}, "task_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Task{}, id).Error
	})
}
