package image

import (
	"context"

	"gorm.io/gorm"

	"image-studio/server/internal/model"
)

type Service struct {
	db  *gorm.DB
	dir string
}

func NewService(db *gorm.DB, dir string) *Service {
	return &Service{db: db, dir: dir}
}

func (s *Service) Dir() string {
	return s.dir
}

// imageWithPrompt 在图片字段之外带出所属任务的提示词。
type imageWithPrompt struct {
	model.Image
	TaskPrompt string `gorm:"column:task_prompt"`
}

func (s *Service) List(ctx context.Context, taskID, before int64, limit int) ([]model.Image, error) {
	if limit <= 0 {
		limit = 24
	}
	if limit > 200 {
		limit = 200
	}
	query := s.db.WithContext(ctx).Model(&model.Image{}).
		Select("images.*, CASE WHEN tasks.type = ? THEN '' ELSE COALESCE(tasks.prompt, '') END AS task_prompt", model.TaskTypeImport).
		Joins("LEFT JOIN tasks ON tasks.id = images.task_id")
	if taskID > 0 {
		query = query.Where("images.task_id = ? OR EXISTS (SELECT 1 FROM task_images WHERE task_images.task_id = ? AND task_images.image_id = images.id)", taskID, taskID)
	}
	if before > 0 {
		query = query.Where("images.id < ?", before)
	}

	rows := make([]imageWithPrompt, 0)
	if err := query.Order("images.id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}

	items := make([]model.Image, 0, len(rows))
	for i := range rows {
		item := rows[i].Image
		item.Prompt = rows[i].TaskPrompt
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) Get(ctx context.Context, id int64) (model.Image, error) {
	var item model.Image
	if err := s.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return model.Image{}, err
	}
	return item, nil
}

// GetInfo 返回图片属性与所属任务的提示词，供预览详情展示。
func (s *Service) GetInfo(ctx context.Context, id int64) (model.Image, error) {
	var row imageWithPrompt
	err := s.db.WithContext(ctx).Model(&model.Image{}).
		Select("images.*, CASE WHEN tasks.type = ? THEN '' ELSE COALESCE(tasks.prompt, '') END AS task_prompt", model.TaskTypeImport).
		Joins("LEFT JOIN tasks ON tasks.id = images.task_id").
		Where("images.id = ?", id).
		First(&row).Error
	if err != nil {
		return model.Image{}, err
	}
	item := row.Image
	item.Prompt = row.TaskPrompt
	return item, nil
}

// Delete 删除图片记录并清理关联，返回待删除的文件路径。
func (s *Service) Delete(ctx context.Context, id int64) (string, error) {
	var path string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item model.Image
		if err := tx.First(&item, id).Error; err != nil {
			return err
		}
		path = item.Path
		if err := tx.Model(&model.Task{}).Where("image_id = ?", id).Update("image_id", nil).Error; err != nil {
			return err
		}
		if err := tx.Where("image_id = ?", id).Delete(&model.ProjectImage{}).Error; err != nil {
			return err
		}
		if err := tx.Where("image_id = ?", id).Delete(&model.TaskImage{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Image{}, id).Error
	})
	return path, err
}
