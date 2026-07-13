package repository

import (
	"errors"

	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ─── Notification history ─────────────────────────────────────────────────────

func (r *NotificationRepository) SaveNotification(n *domain.Notification) error {
	return r.db.Create(n).Error
}

func (r *NotificationRepository) GetNotifications(userID string, limit, offset int) ([]domain.Notification, int64, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, 0, errors.New("invalid user ID")
	}
	base := r.db.Model(&domain.Notification{}).Where("user_id = ?", uid)
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var notifs []domain.Notification
	err = base.Session(&gorm.Session{}).
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&notifs).Error
	return notifs, total, err
}

func (r *NotificationRepository) MarkAsRead(notifID, userID string) error {
	return r.db.Model(&domain.Notification{}).
		Where("id = ? AND user_id = ?", notifID, userID).
		Update("is_read", true).Error
}

func (r *NotificationRepository) GetUnreadCount(userID string) (int64, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return 0, errors.New("invalid user ID")
	}
	var count int64
	err = r.db.Model(&domain.Notification{}).
		Where("user_id = ? AND is_read = false", uid).
		Count(&count).Error
	return count, err
}

func (r *NotificationRepository) MarkAllAsRead(userID string) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return errors.New("invalid user ID")
	}
	return r.db.Model(&domain.Notification{}).
		Where("user_id = ? AND is_read = false", uid).
		Update("is_read", true).Error
}

func (r *NotificationRepository) DeleteNotification(notifID, userID string) error {
	return r.db.Where("id = ? AND user_id = ?", notifID, userID).Delete(&domain.Notification{}).Error
}

func (r *NotificationRepository) DeleteAllNotifications(userID string) error {
	return r.db.Where("user_id = ?", userID).Delete(&domain.Notification{}).Error
}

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
