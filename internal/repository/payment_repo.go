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
