package repository

import (
	"errors"
	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PaymentRepository struct {
	db *gorm.DB
}

func NewPaymentRepository(db *gorm.DB) *PaymentRepository {
	return &PaymentRepository{db: db}
}

func (r *PaymentRepository) Create(p *domain.Payment) error {
	return r.db.Create(p).Error
}

func (r *PaymentRepository) GetByOrderID(orderID uuid.UUID) (*domain.Payment, error) {
	var p domain.Payment
	err := r.db.Where("order_id = ?", orderID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &p, err
}

func (r *PaymentRepository) GetByGatewayTranID(tranID string) (*domain.Payment, error) {
	var p domain.Payment
	err := r.db.Where("gateway_tran_id = ?", tranID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &p, err
}

func (r *PaymentRepository) Update(p *domain.Payment) error {
	return r.db.Save(p).Error
}

// EarningRepository implements EarningRepo.
type EarningRepository struct {
	db *gorm.DB
}

func NewEarningRepository(db *gorm.DB) *EarningRepository {
	return &EarningRepository{db: db}
}

func (r *EarningRepository) Create(e *domain.RiderEarning) error {
	return r.db.Create(e).Error
}

func (r *EarningRepository) GetByRiderID(riderID uuid.UUID, limit, offset int) ([]domain.RiderEarning, int64, error) {
	var items []domain.RiderEarning
	var total int64
	base := r.db.Model(&domain.RiderEarning{}).Where("rider_id = ?", riderID)
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := base.Order("earned_at DESC").Limit(limit).Offset(offset).Find(&items).Error
	return items, total, err
}

func (r *EarningRepository) SumByRiderID(riderID uuid.UUID) (totalGross, totalFee, totalNet float64, err error) {
	row := r.db.Model(&domain.RiderEarning{}).
		Where("rider_id = ?", riderID).
		Select("COALESCE(SUM(base_amount),0), COALESCE(SUM(platform_fee),0), COALESCE(SUM(net_earnings),0)").
		Row()
	err = row.Scan(&totalGross, &totalFee, &totalNet)
	return
}

func (r *EarningRepository) ExistsByOrderID(orderID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.Model(&domain.RiderEarning{}).Where("order_id = ?", orderID).Count(&count).Error
	return count > 0, err
}
