package order

import (
	"context"
	"gorm.io/gorm"
	"image-studio/server/internal/model"
)

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }
func (s *Service) List(ctx context.Context) ([]model.Order, error) {
	items := make([]model.Order, 0)
	err := s.db.WithContext(ctx).Order("id DESC").Limit(100).Find(&items).Error
	return items, err
}
