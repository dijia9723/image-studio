package task

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "golang.org/x/image/webp"
	"gorm.io/gorm"

	"image-studio/server/internal/config"
	"image-studio/server/internal/model"
	"image-studio/server/internal/modules/codex"
	modelmodule "image-studio/server/internal/modules/model"
)

type Runner struct {
	db            *gorm.DB
	dir           string
	models        *modelmodule.Service
	logger        *slog.Logger
	client        *http.Client
	timeout       time.Duration
	codex         *codex.Client
	maxConcurrent int
}

func NewRunner(db *gorm.DB, dir string, models *modelmodule.Service, logger *slog.Logger, generation config.GenerationConfig) *Runner {
	timeout := generation.UpstreamTimeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	maxConcurrent := generation.MaxConcurrentTasks
	if maxConcurrent <= 0 {
		maxConcurrent = config.DefaultMaxConcurrentTasks
	}
	return &Runner{
		db: db, dir: dir, models: models, logger: logger, client: upstreamClient(timeout), timeout: timeout,
		codex: codex.New(timeout, maxConcurrent), maxConcurrent: maxConcurrent,
	}
}

func (r *Runner) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	completed := make(chan struct{}, r.maxConcurrent)
	var workers sync.WaitGroup
	defer workers.Wait()
	active := 0
	for ctx.Err() == nil {
		for active < r.maxConcurrent && ctx.Err() == nil {
			item, err := r.claimNext(ctx)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				break
			}
			if err != nil {
				if ctx.Err() == nil {
					r.logger.Error("领取任务失败", "error", err)
				}
				break
			}
			active++
			workers.Go(func() {
				if err := r.process(ctx, item); err != nil {
					r.logger.Error("任务执行异常", "task_id", item.ID, "error", err)
				}
				completed <- struct{}{}
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-completed:
			active--
		case <-ticker.C:
		}
	}
}

func (r *Runner) claimNext(ctx context.Context) (model.Task, error) {
	var item model.Task
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("status = ?", model.TaskQueued).Order("id").First(&item).Error; err != nil {
			return err
		}
		return tx.Model(&item).Updates(map[string]any{"status": model.TaskRunning, "progress": 10, "updated_at": time.Now().Format(time.RFC3339Nano)}).Error
	})
	return item, err
}

func (r *Runner) process(ctx context.Context, item model.Task) error {
	if err := r.execute(ctx, item); err != nil {
		message := []rune(err.Error())
		if len(message) > 500 {
			message = message[:500]
		}
		finalize, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		item.Status = model.TaskRunning
		return r.db.WithContext(finalize).Transaction(func(tx *gorm.DB) error {
			return finishWithoutResult(tx, item, model.TaskFailed, string(message))
		})
	}
	return nil
}

func (r *Runner) execute(ctx context.Context, item model.Task) error {
	db := r.db.WithContext(ctx)
	mdl, err := r.models.Get(db, item.ModelID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("模型不存在或已被删除")
	}
	if err != nil {
		return err
	}
	if !mdl.Available {
		return errors.New("模型配置不可用")
	}
	var input model.TaskInput
	if err := db.First(&input, "task_id = ?", item.ID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	p, err := parseParams(item.Params, mdl, input)
	if err != nil {
		return err
	}
	images, err := r.generate(ctx, item.ID, mdl, item.Prompt, p, input)
	if err != nil {
		return err
	}
	return r.saveResults(ctx, item.ID, images)
}

func (r *Runner) saveResults(ctx context.Context, taskID int64, images [][]byte) (err error) {
	if len(images) == 0 {
		return errors.New("生成结果为空")
	}
	now := time.Now().Format(time.RFC3339Nano)
	items := make([]model.Image, 0, len(images))
	defer func() {
		if err != nil {
			for _, item := range items {
				_ = os.Remove(item.Path)
			}
		}
	}()
	for i, data := range images {
		if len(data) > maxImageBytes {
			return errors.New("单张生成结果超过 32 MB")
		}
		info, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return errors.New("上游返回的数据不是可读取的图片")
		}
		if format == "jpeg" {
			format = "jpg"
		}
		file, err := os.CreateTemp(r.dir, fmt.Sprintf("task-%d-%02d-*.%s", taskID, i+1, format))
		if err != nil {
			return err
		}
		items = append(items, model.Image{TaskID: &taskID, FileName: filepath.Base(file.Name()), Path: file.Name(),
			Width: info.Width, Height: info.Height, Format: format, Size: int64(len(data)), CreatedAt: now})
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return err
		}
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Task{}).Where("id = ?", taskID).Updates(map[string]any{
			"status": model.TaskSucceeded, "progress": 100, "image_id": items[0].ID, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.TaskInput{}, "task_id = ?", taskID).Error
	})
}
