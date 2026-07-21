package repository

import (
	"errors"
	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type promoRepo struct {
	db *gorm.DB
}

func NewPromoRepo(db *gorm.DB) PromoRepo {
	return &promoRepo{db: db}
}

func (r *promoRepo) GetPromoByCode(code string) (*domain.PromoCode, error) {
	var promo domain.PromoCode
	err := r.db.Where("code = ?", code).First(&promo).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Return nil promo if not found
		}
		return nil, err
	}
	return &promo, nil
}

func (r *promoRepo) GetUserUsageCount(promoID, customerID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.Model(&domain.PromoUsage{}).
		Where("promo_id = ? AND customer_id = ?", promoID, customerID).
		Count(&count).Error
	return count, err
}

func (r *promoRepo) RecordUsage(usage *domain.PromoUsage) error {
	return r.db.Create(usage).Error
}

func (r *promoRepo) IncrementTotalUses(promoID uuid.UUID) error {
	return r.db.Model(&domain.PromoCode{}).
		Where("id = ?", promoID).
		Update("total_uses", gorm.Expr("total_uses + 1")).Error
}

func (r *promoRepo) GetActivePromos() ([]domain.PromoCode, error) {
	var promos []domain.PromoCode
	now := gorm.Expr("NOW()")
	err := r.db.Where("is_active = ? AND valid_from <= ? AND valid_until >= ?", true, now, now).
		Find(&promos).Error
	return promos, err
}

func (r *promoRepo) CreatePromo(promo *domain.PromoCode) error {
	return r.db.Create(promo).Error
}
