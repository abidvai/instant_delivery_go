package repository

import (
	"errors"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/pkg/cache"

	"gorm.io/gorm"
)

const pendingRidersCacheTTL = 30 * time.Second
const pendingRidersCacheKey = "riders:pending"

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
	err := r.db.Where("id = ?", id).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // User not found
		}
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) UpdateUser(user *domain.User) error {
	err := r.db.Save(user).Error
	if err == nil {
		cache.Delete("user:profile:"+user.ID.String(), pendingRidersCacheKey)
	}
	return err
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
	if v, ok := cache.Get[[]domain.User](pendingRidersCacheKey); ok {
		return *v, nil
	}
	var riders []domain.User
	err := r.db.Preload("Documents").Where("role = ? AND verification_status = ?", domain.RoleRider, "pending").Find(&riders).Error
	if err == nil {
		cache.Set(pendingRidersCacheKey, riders, pendingRidersCacheTTL)
	}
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
	err := r.db.Save(doc).Error
	if err == nil {
		cache.Delete(pendingRidersCacheKey)
	}
	return err
}

func (r *UserRepository) GetRiderDocumentsByUserID(userID string) ([]domain.RiderDocument, error) {
	var docs []domain.RiderDocument
	err := r.db.Where("user_id = ?", userID).Order("created_at ASC").Find(&docs).Error
	return docs, err
}

// GetUsersFiltered returns a paginated, filtered list of users for admin
// management, plus the total matching count (for pagination). Any filter
// left empty is not applied. search matches phone/name/email (ILIKE).
func (r *UserRepository) GetUsersFiltered(role, status, verificationStatus, search string, limit, offset int) ([]domain.User, int64, error) {
	base := r.db.Model(&domain.User{})
	if role != "" {
		base = base.Where("role = ?", role)
	}
	if status != "" {
		base = base.Where("status = ?", status)
	}
	if verificationStatus != "" {
		base = base.Where("verification_status = ?", verificationStatus)
	}
	if search != "" {
		like := "%" + search + "%"
		base = base.Where("phone ILIKE ? OR name ILIKE ? OR email ILIKE ?", like, like, like)
	}

	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query := base.Session(&gorm.Session{}).Order("created_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}

	var users []domain.User
	if err := query.Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (r *UserRepository) GetUserByGoogleID(googleID string) (*domain.User, error) {
	var user domain.User
	err := r.db.Where("google_id = ?", googleID).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) GetUserByEmail(email string) (*domain.User, error) {
	var user domain.User
	err := r.db.Where("email = ?", email).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

// GetSMSOptInPhones returns phone numbers of users who have sms_alerts enabled,
// batched for large-scale broadcasting.
func (r *UserRepository) GetSMSOptInPhones(batchSize, offset int) ([]string, error) {
	var phones []string
	err := r.db.Model(&domain.User{}).
		Where("is_phone_verified = true AND status = 'active' AND notification_preferences->>'sms_alerts' = 'true'").
		Order("created_at ASC").
		Limit(batchSize).
		Offset(offset).
		Pluck("phone", &phones).Error
	return phones, err
}

// GetActiveUserIDs returns IDs of active verified users for push broadcast.
func (r *UserRepository) GetActiveUserIDs(batchSize, offset int) ([]string, error) {
	var ids []string
	err := r.db.Model(&domain.User{}).
		Where("is_phone_verified = true AND status = 'active'").
		Order("created_at ASC").
		Limit(batchSize).
		Offset(offset).
		Pluck("id::text", &ids).Error
	return ids, err
}
