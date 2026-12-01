package modelmodule

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"image-studio/server/internal/model"
)

const (
	orderKindModel    = "model"
	orderKindProvider = "provider"
)

func (s *Service) orderPositions(ctx context.Context, kind string) (map[int64]int, error) {
	entries := make([]model.OrderEntry, 0)
	if err := s.db.WithContext(ctx).Where("kind = ?", kind).Find(&entries).Error; err != nil {
		return nil, err
	}
	positions := make(map[int64]int, len(entries))
	for _, entry := range entries {
		positions[entry.EntityID] = entry.Position
	}
	return positions, nil
}

// sortModelsByPosition 先按服务商排序分组，再按模型自身排序。
// providerRanks 为 nil 时只按模型排序，用于只涉及单个服务商的场景。
func sortModelsByPosition(items []model.Model, positions map[int64]int, providerRanks map[int64]int) {
	sort.SliceStable(items, func(i, j int) bool {
		if providerRanks != nil {
			leftProvider, leftProviderOrdered := providerRanks[modelProviderID(items[i])]
			rightProvider, rightProviderOrdered := providerRanks[modelProviderID(items[j])]
			if leftProviderOrdered != rightProviderOrdered {
				return leftProviderOrdered
			}
			if leftProviderOrdered && leftProvider != rightProvider {
				return leftProvider < rightProvider
			}
		}
		left, leftOrdered := positions[items[i].ID]
		right, rightOrdered := positions[items[j].ID]
		if leftOrdered != rightOrdered {
			return leftOrdered
		}
		return leftOrdered && left < right
	})
}

func modelProviderID(item model.Model) int64 {
	if item.ProviderID == nil {
		return 0
	}
	return *item.ProviderID
}

// providerRanks 返回与服务商列表一致的优先级序号。
func (s *Service) providerRanks(ctx context.Context) (map[int64]int, error) {
	items := make([]model.Provider, 0)
	if err := s.db.WithContext(ctx).Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	positions, err := s.orderPositions(ctx, orderKindProvider)
	if err != nil {
		return nil, err
	}
	all := append(items, s.builtins...)
	sortProvidersByPosition(all, positions)
	ranks := make(map[int64]int, len(all))
	for index, item := range all {
		ranks[item.ID] = index
	}
	return ranks, nil
}

func sortProvidersByPosition(items []model.Provider, positions map[int64]int) {
	sort.SliceStable(items, func(i, j int) bool {
		left, leftOrdered := positions[items[i].ID]
		right, rightOrdered := positions[items[j].ID]
		if leftOrdered != rightOrdered {
			return leftOrdered
		}
		return leftOrdered && left < right
	})
}

// placeFirst 把新条目放到当前排序最前面，保证新增的模型或服务商优先展示。
func placeFirst(tx *gorm.DB, kind string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	var first model.OrderEntry
	err := tx.Where("kind = ?", kind).Order("position ASC").First(&first).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 用户尚未拖拽过：沿用原有 id DESC 顺序，新增条目自然排在最前。
		return nil
	}
	if err != nil {
		return err
	}
	base := first.Position
	entries := make([]model.OrderEntry, 0, len(ids))
	for index, id := range ids {
		entries = append(entries, model.OrderEntry{
			Kind: kind, EntityID: id, Position: base - len(ids) + index,
		})
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "kind"}, {Name: "entity_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"position"}),
	}).Create(&entries).Error
}

func deleteOrderEntry(tx *gorm.DB, kind string, id int64) error {
	return tx.Where("kind = ? AND entity_id = ?", kind, id).Delete(&model.OrderEntry{}).Error
}

func (s *Service) Reorder(ctx context.Context, ids []int64) error {
	valid, err := s.modelIDs(ctx)
	if err != nil {
		return err
	}
	return s.reorder(ctx, orderKindModel, ids, valid)
}

func (s *Service) ReorderProviders(ctx context.Context, ids []int64) error {
	valid, err := s.providerIDs(ctx)
	if err != nil {
		return err
	}
	return s.reorder(ctx, orderKindProvider, ids, valid)
}

func (s *Service) reorder(ctx context.Context, kind string, ids []int64, valid map[int64]bool) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: 排序列表不能为空", ErrInvalid)
	}
	seen := make(map[int64]bool, len(ids))
	entries := make([]model.OrderEntry, 0, len(ids))
	for position, id := range ids {
		if !valid[id] {
			return fmt.Errorf("%w: 排序列表包含未知条目", ErrInvalid)
		}
		if seen[id] {
			return fmt.Errorf("%w: 排序列表包含重复条目", ErrInvalid)
		}
		seen[id] = true
		entries = append(entries, model.OrderEntry{Kind: kind, EntityID: id, Position: position})
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "kind"}, {Name: "entity_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"position"}),
	}).CreateInBatches(&entries, 50).Error
}

func (s *Service) modelIDs(ctx context.Context) (map[int64]bool, error) {
	ids := make([]int64, 0)
	if err := s.db.WithContext(ctx).Model(&model.Model{}).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	valid := make(map[int64]bool, len(ids)+len(s.presets))
	for _, id := range ids {
		valid[id] = true
	}
	for _, preset := range s.presets {
		valid[preset.ID] = true
	}
	return valid, nil
}

func (s *Service) providerIDs(ctx context.Context) (map[int64]bool, error) {
	ids := make([]int64, 0)
	if err := s.db.WithContext(ctx).Model(&model.Provider{}).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	valid := make(map[int64]bool, len(ids)+len(s.builtins))
	for _, id := range ids {
		valid[id] = true
	}
	for _, provider := range s.builtins {
		valid[provider.ID] = true
	}
	return valid, nil
}
