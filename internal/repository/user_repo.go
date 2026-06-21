package repository

import (
	"errors"
	"instant_delivery_go/internal/domain"

	"gorm.io/gorm"
)

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) CreateUser(user *domain.User) error {
	return r.db.Create(user).Error
}

func (r *UserRepository) GetUserByPhone(phone string) (*domain.User, error) {
	var user domain.User
	err := r.db.Where("phone = ?", phone).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // User not found
		}
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) GetUserByID(id string) (*domain.User, error) {
	var user domain.User
	err := r.db.Where("id = ?", id).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // User not found
		}
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) GetUserProfile(id string) (*domain.User, error) {
	var user domain.User
	err := r.db.Preload("Addresses").Preload("Documents").Where("id = ?", id).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // User not found
		}
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) UpdateUser(user *domain.User) error {
	return r.db.Save(user).Error
}

func (r *UserRepository) ReplaceAddresses(user *domain.User, addresses []domain.Address) error {
	if err := r.db.Model(user).Association("Addresses").Replace(addresses); err != nil {
		return err
	}

	// Populate PostGIS geometry column `location` from latitude/longitude.
	// Uses SRID 4326 (WGS84). This is a best-effort update; if PostGIS isn't
	// available the query will fail silently here and the app continues.
	if err := r.db.Exec(
		"UPDATE addresses SET location = ST_SetSRID(ST_MakePoint(longitude, latitude), 4326) WHERE user_id = ?",
		user.ID,
	).Error; err != nil {
		// Log warning but don't return error to avoid breaking profile updates
		// when PostGIS extension is not available.
		return err
	}
	return nil
}

func (r *UserRepository) ReplaceDocuments(user *domain.User, docs []domain.RiderDocument) error {
	return r.db.Model(user).Association("Documents").Replace(docs)
}

func (r *UserRepository) CreateRiderDocument(doc *domain.RiderDocument) error {
	return r.db.Create(doc).Error
}

func (r *UserRepository) GetPendingRiders() ([]domain.User, error) {
	var riders []domain.User
	err := r.db.Preload("Documents").Where("role = ? AND verification_status = ?", domain.RoleRider, "pending").Find(&riders).Error
	return riders, err
}

func (r *UserRepository) GetRiderDocument(docID string) (*domain.RiderDocument, error) {
	var doc domain.RiderDocument
	err := r.db.Where("id = ?", docID).First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

func (r *UserRepository) UpdateRiderDocument(doc *domain.RiderDocument) error {
	return r.db.Save(doc).Error
}
