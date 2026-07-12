package repository

import (
	"errors"

	"instant_delivery_go/internal/domain"

	"gorm.io/gorm"
)

type AddressRepository struct {
	db *gorm.DB
}

func NewAddressRepository(db *gorm.DB) *AddressRepository {
	return &AddressRepository{db: db}
}

func (r *AddressRepository) GetAddresses(userID string) ([]domain.Address, error) {
	var addresses []domain.Address
	err := r.db.Where("user_id = ?", userID).Order("is_default DESC, created_at ASC").Find(&addresses).Error
	return addresses, err
}

func (r *AddressRepository) CreateAddress(a *domain.Address) error {
	if err := r.db.Create(a).Error; err != nil {
		return err
	}
	return r.db.Exec(
		`UPDATE addresses SET location = ST_SetSRID(ST_MakePoint(?, ?), 4326) WHERE id = ?`,
		a.Longitude, a.Latitude, a.ID,
	).Error
}

func (r *AddressRepository) GetAddressByID(id, userID string) (*domain.Address, error) {
	var a domain.Address
	err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&a).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

func (r *AddressRepository) UpdateAddress(a *domain.Address) error {
	if err := r.db.Model(a).Updates(map[string]interface{}{
		"label":        a.Label,
		"address_line": a.AddressLine,
		"area":         a.Area,
		"city":         a.City,
		"latitude":     a.Latitude,
		"longitude":    a.Longitude,
		"is_default":   a.IsDefault,
	}).Error; err != nil {
		return err
	}
	return r.db.Exec(
		`UPDATE addresses SET location = ST_SetSRID(ST_MakePoint(?, ?), 4326) WHERE id = ?`,
		a.Longitude, a.Latitude, a.ID,
	).Error
}

func (r *AddressRepository) DeleteAddress(id, userID string) error {
	return r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&domain.Address{}).Error
}

func (r *AddressRepository) ClearDefault(userID string) error {
	return r.db.Model(&domain.Address{}).
		Where("user_id = ? AND is_default = true", userID).
		Update("is_default", false).Error
}

// SetDefaultAtomic clears all defaults and sets the given address as default
// in a single transaction — prevents two addresses ending up as default under
// concurrent requests.
func (r *AddressRepository) SetDefaultAtomic(addressID, userID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&domain.Address{}).
			Where("user_id = ? AND is_default = true", userID).
			Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&domain.Address{}).
			Where("id = ? AND user_id = ?", addressID, userID).
			Update("is_default", true).Error
	})
}
