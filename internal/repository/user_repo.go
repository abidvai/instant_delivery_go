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
	return r.db.Model(user).Association("Addresses").Replace(addresses)
}

func (r *UserRepository) ReplaceDocuments(user *domain.User, docs []domain.UserDocument) error {
	return r.db.Model(user).Association("Documents").Replace(docs)
}

func (r *UserRepository) CreateUserDocument(doc *domain.UserDocument) error {
	return r.db.Create(doc).Error
}

func (r *UserRepository) GetPendingRiders() ([]domain.User, error) {
	var riders []domain.User
	err := r.db.Preload("Documents").Where("role = ? AND verification_status = ?", domain.RoleRider, "pending").Find(&riders).Error
	return riders, err
}

func (r *UserRepository) GetUserDocument(docID string) (*domain.UserDocument, error) {
	var doc domain.UserDocument
	err := r.db.Where("id = ?", docID).First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

func (r *UserRepository) UpdateUserDocument(doc *domain.UserDocument) error {
	return r.db.Save(doc).Error
}
