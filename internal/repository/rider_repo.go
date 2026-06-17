package repository

import (
	"instant_delivery_go/internal/domain"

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
	err := r.db.Where("user_id = ?", userID).First(&rider).Error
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
