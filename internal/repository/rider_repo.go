package repository

import (
	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RiderRepository struct {
	db *gorm.DB
}

func NewRiderRepository(db *gorm.DB) *RiderRepository {
	return &RiderRepository{db: db}
}

func (r *RiderRepository) CreateRider(rider *domain.Rider) error {
	return r.db.Create(rider).Error
}

func (r *RiderRepository) GetRiderByUserID(userID string) (*domain.Rider, error) {
	var rider domain.Rider
	err := r.db.Preload("User").Preload("Vehicles").Where("user_id = ?", userID).First(&rider).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &rider, nil
}

func (r *RiderRepository) CreateVehicle(vehicle *domain.Vehicle) error {
	return r.db.Create(vehicle).Error
}

func (r *RiderRepository) UpdateRider(rider *domain.Rider) error {
	return r.db.Save(rider).Error
}

func (r *RiderRepository) UpdateVehicle(vehicle *domain.Vehicle) error {
	return r.db.Save(vehicle).Error
}

func (r *RiderRepository) HasActiveOrders(riderID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.Table("order_claims").
		Joins("JOIN orders ON orders.id = order_claims.order_id").
		Where("order_claims.rider_id = ? AND orders.status IN (?, ?)", riderID, "CLAIMED", "PICKED_UP").
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

