package credit

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"image-studio/server/internal/model"
)

var (
	ErrInsufficientCredits = errors.New("insufficient credits")
	ErrInvalidRedeemCode   = errors.New("invalid redeem code")
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// ProvisionRedeemCodes adds operator-issued codes without reactivating redeemed codes.
func ProvisionRedeemCodes(db *gorm.DB, codes map[string]int64) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for code, amount := range codes {
			if code == "" || code != strings.TrimSpace(code) || amount <= 0 || code == "WELCOME-100" || code == "MUSE-500" {
				return errors.New("credits.redeem_codes 包含无效配置")
			}
			item := model.RedeemCode{Code: code, Credits: amount, CreatedAt: time.Now().Format(time.RFC3339Nano)}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) Balance(ctx context.Context) (model.CreditAccount, error) {
	var account model.CreditAccount
	err := s.db.WithContext(ctx).Where("id = 1").First(&account).Error
	return account, err
}

func (s *Service) Logs(ctx context.Context, limit int) ([]model.CreditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	logs := make([]model.CreditLog, 0)
	err := s.db.WithContext(ctx).Order("id DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

// Deduct 在独立事务内扣减积分并记录流水。
func (s *Service) Deduct(ctx context.Context, amount int64, reason string) error {
	if amount <= 0 {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return DeductTx(tx, amount, reason)
	})
}

// DeductTx 在给定事务内扣减积分，供任务创建等跨表操作复用。
func DeductTx(tx *gorm.DB, amount int64, reason string) error {
	if amount <= 0 {
		return nil
	}
	now := time.Now().Format(time.RFC3339)
	result := tx.Model(&model.CreditAccount{}).
		Where("id = 1 AND balance >= ?", amount).
		Updates(map[string]any{
			"balance":    gorm.Expr("balance - ?", amount),
			"updated_at": now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrInsufficientCredits
	}
	return insertLog(tx, -amount, reason, now)
}

// Add 在独立事务内增加积分并记录流水。
func (s *Service) Add(ctx context.Context, amount int64, reason string) error {
	if amount <= 0 {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return AddTx(tx, amount, reason)
	})
}

// AddTx 在给定事务内增加积分。
func AddTx(tx *gorm.DB, amount int64, reason string) error {
	if amount <= 0 {
		return nil
	}
	now := time.Now().Format(time.RFC3339)
	if err := tx.Model(&model.CreditAccount{}).Where("id = 1").
		Updates(map[string]any{
			"balance":    gorm.Expr("balance + ?", amount),
			"updated_at": now,
		}).Error; err != nil {
		return err
	}
	return insertLog(tx, amount, reason, now)
}

// Redeem 核销兑换码并增加积分。
func (s *Service) Redeem(ctx context.Context, code string) (model.CreditAccount, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item model.RedeemCode
		err := tx.Where("code = ?", code).First(&item).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidRedeemCode
		}
		if err != nil {
			return err
		}
		if item.UsedAt != nil {
			return ErrInvalidRedeemCode
		}

		now := time.Now().Format(time.RFC3339)
		result := tx.Model(&model.RedeemCode{}).
			Where("id = ? AND used_at IS NULL", item.ID).
			Update("used_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrInvalidRedeemCode
		}
		return AddTx(tx, item.Credits, "兑换积分")
	})
	if err != nil {
		return model.CreditAccount{}, err
	}
	return s.Balance(ctx)
}

func insertLog(tx *gorm.DB, change int64, reason, now string) error {
	var account model.CreditAccount
	if err := tx.Where("id = 1").First(&account).Error; err != nil {
		return err
	}
	return tx.Create(&model.CreditLog{
		Change:    change,
		Balance:   account.Balance,
		Reason:    reason,
		CreatedAt: now,
	}).Error
}
