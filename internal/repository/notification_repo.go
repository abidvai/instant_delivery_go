package repository

import (
	"errors"

	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type NotificationRepository struct {
	db *gorm.DB
}

func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func (r *NotificationRepository) UpsertDeviceToken(userID, token, platform string) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return errors.New("invalid user ID")
	}
	dt := domain.DeviceToken{
		UserID:   uid,
		Token:    token,
		Platform: platform,
	}
	// On token collision, update user_id and platform (token can be reassigned
	// to a different account after reinstall).
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "token"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_id", "platform", "updated_at"}),
	}).Create(&dt).Error
}

func (r *NotificationRepository) GetTokensByUserID(userID string) ([]string, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, errors.New("invalid user ID")
	}
	var tokens []string
	err = r.db.Model(&domain.DeviceToken{}).
		Where("user_id = ?", uid).
		Pluck("token", &tokens).Error
	return tokens, err
}

func (r *NotificationRepository) DeleteToken(token string) error {
	return r.db.Where("token = ?", token).Delete(&domain.DeviceToken{}).Error
}
