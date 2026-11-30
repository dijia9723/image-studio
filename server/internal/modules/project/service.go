package project

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"image-studio/server/internal/model"
)

var (
	ErrProjectNotFound = errors.New("project not found")
	ErrImageNotFound   = errors.New("image not found")
	ErrLastProject     = errors.New("at least one project is required")
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context) ([]model.Project, error) {
	items := make([]model.Project, 0)
	if err := s.db.WithContext(ctx).Order("updated_at DESC, id DESC").Limit(100).Find(&items).Error; err != nil {
		return nil, err
	}
	for i := range items {
		covers, count, err := s.assets(ctx, items[i].ID)
		if err != nil {
			return nil, err
		}
		items[i].Covers = covers
		items[i].ImageCount = count
	}
	return items, nil
}

func (s *Service) Get(ctx context.Context, id int64) (model.Project, error) {
	var item model.Project
	if err := s.db.WithContext(ctx).First(&item, id).Error; err != nil {
		return model.Project{}, err
	}
	covers, count, err := s.assets(ctx, id)
	if err != nil {
		return model.Project{}, err
	}
	item.Covers = covers
	item.ImageCount = count
	return item, nil
}

func (s *Service) Create(ctx context.Context, name, description string) (model.Project, error) {
	now := time.Now().Format(time.RFC3339)
	item := model.Project{
		Name:        name,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.db.WithContext(ctx).Create(&item).Error; err != nil {
		return model.Project{}, err
	}
	return s.Get(ctx, item.ID)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var exists int64
		if err := tx.Model(&model.Project{}).Where("id = ?", id).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			return gorm.ErrRecordNotFound
		}
		var fallback model.Project
		if err := tx.Where("id <> ?", id).Order("updated_at DESC, id DESC").First(&fallback).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrLastProject
			}
			return err
		}
		now := time.Now().Format(time.RFC3339)
		if err := tx.Model(&model.Task{}).Where("project_id = ?", id).Update("project_id", fallback.ID).Error; err != nil {
			return err
		}
		var imageIDs []int64
		if err := tx.Model(&model.ProjectImage{}).Where("project_id = ?", id).Pluck("image_id", &imageIDs).Error; err != nil {
			return err
		}
		for _, imageID := range imageIDs {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&model.ProjectImage{ProjectID: fallback.ID, ImageID: imageID, CreatedAt: now}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("project_id = ?", id).Delete(&model.ProjectImage{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Project{}).Where("id = ?", fallback.ID).Update("updated_at", now).Error; err != nil {
			return err
		}
		result := tx.Delete(&model.Project{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (s *Service) AddImage(ctx context.Context, projectID, imageID int64) error {
	now := time.Now().Format(time.RFC3339Nano)
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Project{}).Where("id = ?", projectID).Update("updated_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrProjectNotFound
		}
		var item model.Image
		if err := tx.First(&item, imageID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrImageNotFound
			}
			return err
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&model.ProjectImage{ProjectID: projectID, ImageID: imageID, CreatedAt: now}).Error; err != nil {
			return err
		}
		var taskCount int64
		linkedTasks := tx.Model(&model.TaskImage{}).Select("task_id").Where("image_id = ?", imageID)
		if err := tx.Model(&model.Task{}).Where("project_id = ? AND (id = ? OR id IN (?))", projectID, item.TaskID, linkedTasks).
			Count(&taskCount).Error; err != nil || taskCount > 0 {
			return err
		}
		task := model.NewImportTask(projectID, item.FileName, now)
		if err := tx.Create(&task).Error; err != nil {
			return err
		}
		return tx.Create(&model.TaskImage{TaskID: task.ID, ImageID: imageID}).Error
	})
}

func (s *Service) RemoveImage(ctx context.Context, projectID, imageID int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ? AND image_id = ?", projectID, imageID).
			Delete(&model.ProjectImage{}).Error; err != nil {
			return err
		}
		projectTasks := tx.Model(&model.Task{}).Select("id").Where("project_id = ?", projectID)
		if err := tx.Where("image_id = ? AND task_id IN (?)", imageID, projectTasks).Delete(&model.TaskImage{}).Error; err != nil {
			return err
		}
		projectImports := tx.Model(&model.Task{}).Select("id").Where("project_id = ? AND type = ?", projectID, model.TaskTypeImport)
		if err := tx.Model(&model.Image{}).Where("id = ? AND task_id IN (?)", imageID, projectImports).Update("task_id", nil).Error; err != nil {
			return err
		}
		return tx.Model(&model.Project{}).Where("id = ?", projectID).Update("updated_at", time.Now().Format(time.RFC3339)).Error
	})
}

// imageWithPrompt 在图片字段之外带出所属任务的提示词。
type imageWithPrompt struct {
	model.Image
	TaskPrompt string `gorm:"column:task_prompt"`
}

// projectImages 归集项目下的图片：任务归属到项目的生成结果，以及手动加入项目的图片。
func (s *Service) projectImages(ctx context.Context, projectID int64) *gorm.DB {
	return s.db.WithContext(ctx).Model(&model.Image{}).
		Joins("LEFT JOIN tasks ON tasks.id = images.task_id").
		Joins("LEFT JOIN project_images ON project_images.image_id = images.id AND project_images.project_id = ?", projectID).
		Where("tasks.project_id = ? OR project_images.image_id IS NOT NULL", projectID)
}

func (s *Service) Images(ctx context.Context, projectID, before int64, limit int) ([]model.Image, error) {
	if err := s.mustExist(ctx, &model.Project{}, projectID, ErrProjectNotFound); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 24
	}
	if limit > 200 {
		limit = 200
	}
	rows := make([]imageWithPrompt, 0)
	query := s.projectImages(ctx, projectID)
	if before > 0 {
		query = query.Where("images.id < ?", before)
	}
	if err := query.
		Select("images.*, CASE WHEN tasks.type = ? THEN '' ELSE COALESCE(tasks.prompt, '') END AS task_prompt", model.TaskTypeImport).
		Order("images.id DESC").Limit(limit).Find(&rows).Error; err != nil {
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

func (s *Service) assets(ctx context.Context, projectID int64) ([]int64, int, error) {
	var count int64
	if err := s.projectImages(ctx, projectID).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	covers := make([]int64, 0, 4)
	if err := s.projectImages(ctx, projectID).
		Order("images.id DESC").Limit(4).Pluck("images.id", &covers).Error; err != nil {
		return nil, 0, err
	}
	return covers, int(count), nil
}

func (s *Service) mustExist(ctx context.Context, entity any, id int64, notFound error) error {
	var count int64
	if err := s.db.WithContext(ctx).Model(entity).Where("id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return notFound
	}
	return nil
}
