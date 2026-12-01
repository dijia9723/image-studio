package model

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type dataMigration struct {
	Name string `gorm:"primaryKey"`
}

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&Provider{}, &Model{}, &HiddenModel{}, &OrderEntry{}, &Task{}, &TaskImage{}, &TaskInput{}, &TaskExchange{}, &Image{}, &CreditAccount{}, &CreditLog{}, &RedeemCode{}, &Order{}, &Project{}, &ProjectImage{}, &dataMigration{}); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.FirstOrCreate(&CreditAccount{ID: 1}).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE tasks SET model_name = COALESCE((SELECT name FROM models WHERE models.id = tasks.model_id), '') WHERE model_name IS NULL OR model_name = ''").Error; err != nil {
			return err
		}
		if err := tx.Where("LOWER(TRIM(provider)) = ?", "mock").Delete(&Model{}).Error; err != nil {
			return err
		}
		if err := migrateModelProviders(tx); err != nil {
			return err
		}
		if err := tx.Where("code IN ?", []string{"WELCOME-100", "MUSE-500"}).Delete(&RedeemCode{}).Error; err != nil {
			return err
		}
		if err := ensureProjects(tx); err != nil {
			return err
		}
		return migrateImportedImages(tx)
	})
}

func migrateImportedImages(tx *gorm.DB) error {
	marker := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&dataMigration{Name: "import-tasks"})
	if marker.Error != nil || marker.RowsAffected == 0 {
		return marker.Error
	}
	var links []struct {
		ProjectID int64
		ImageID   int64
		SourceID  *int64
		Path      string
		LinkedAt  string
	}
	if err := tx.Table("project_images AS links").
		Select("links.project_id, links.image_id, tasks.id AS source_id, images.path, links.created_at AS linked_at").
		Joins("JOIN images ON images.id = links.image_id").
		Joins("JOIN projects ON projects.id = links.project_id").
		Joins("LEFT JOIN tasks ON tasks.id = images.task_id").
		Where("tasks.project_id IS NULL OR tasks.project_id <> links.project_id").
		Order("links.project_id, links.created_at DESC, links.image_id DESC").Find(&links).Error; err != nil {
		return err
	}
	// One legacy task per project, because older project links have no batch ID.
	var projectID, taskID int64
	for _, link := range links {
		name := filepath.Base(strings.ReplaceAll(link.Path, "\\", "/"))
		if link.SourceID == nil && !strings.HasPrefix(name, "import-") {
			// A result pinned by deleting a generation task must stay without a task.
			continue
		}
		if link.ProjectID != projectID {
			task := NewImportTask(link.ProjectID, "历史导入素材", link.LinkedAt)
			if err := tx.Create(&task).Error; err != nil {
				return err
			}
			projectID, taskID = link.ProjectID, task.ID
		}
		if err := tx.Create(&TaskImage{TaskID: taskID, ImageID: link.ImageID}).Error; err != nil {
			return err
		}
	}
	return nil
}

// ensureProjects 保证至少有一个工作空间，并把旧的未归属任务收进最近更新的项目。
func ensureProjects(tx *gorm.DB) error {
	var count int64
	if err := tx.Model(&Project{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		now := time.Now().Format(time.RFC3339)
		item := Project{Name: "默认项目", CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		return tx.Model(&Task{}).Where("project_id IS NULL").Update("project_id", item.ID).Error
	}
	var latest Project
	if err := tx.Order("updated_at DESC, id DESC").First(&latest).Error; err != nil {
		return err
	}
	return tx.Model(&Task{}).Where("project_id IS NULL").Update("project_id", latest.ID).Error
}

func migrateModelProviders(tx *gorm.DB) error {
	var legacy []Model
	if err := tx.Where("provider_id IS NULL").Order("id").Find(&legacy).Error; err != nil {
		return err
	}
	if len(legacy) == 0 {
		return nil
	}
	type connection struct{ protocol, url, key string }
	byConnection := make(map[connection]int64)
	var providers []Provider
	if err := tx.Order("id").Find(&providers).Error; err != nil {
		return err
	}
	for _, provider := range providers {
		key := connection{provider.Protocol, provider.BaseURL, provider.APIKey}
		if byConnection[key] == 0 {
			byConnection[key] = provider.ID
		}
	}
	for _, item := range legacy {
		protocol := strings.TrimSpace(item.LegacyProvider)
		if item.RemoteModel == "" {
			var previous struct{ Model string }
			_ = json.Unmarshal([]byte(item.Params), &previous)
			item.RemoteModel = strings.TrimSpace(previous.Model)
			if item.RemoteModel == "" {
				item.RemoteModel = strings.ToLower(strings.Join(strings.Fields(item.Name), "-"))
			}
			if strings.HasPrefix(item.RemoteModel, "gpt-image-") {
				protocol, item.SupportsEdit = "gpt-image", true
				item.SupportsGIF = strings.HasPrefix(item.RemoteModel, "gpt-image-2.6-")
			}
		}
		key := connection{protocol, strings.TrimSpace(item.LegacyBaseURL), strings.TrimSpace(item.LegacyAPIKey)}
		providerID := byConnection[key]
		if providerID == 0 {
			provider := Provider{Name: item.Name + " 服务商", Protocol: key.protocol, BaseURL: key.url, APIKey: key.key, CreatedAt: item.CreatedAt}
			if err := tx.Create(&provider).Error; err != nil {
				return err
			}
			providerID = provider.ID
			byConnection[key] = providerID
		}
		if err := tx.Model(&Model{}).Where("id = ?", item.ID).Updates(map[string]any{
			"provider_id": providerID, "remote_model": item.RemoteModel, "supports_edit": item.SupportsEdit,
			"supports_gif": item.SupportsGIF, "provider": "", "base_url": "", "api_key": "",
		}).Error; err != nil {
			return err
		}
	}
	return nil
}
