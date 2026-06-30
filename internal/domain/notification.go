package domain

import (
	"time"

	"github.com/google/uuid"
)

// DeviceToken stores an FCM registration token for a user's device.
// One user may have multiple tokens (phone + tablet, or token refreshed after
// reinstall). The token column has a unique index so upsert-by-token is safe.
type DeviceToken struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID    uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"`
	Token     string    `gorm:"type:varchar(4096);not null;uniqueIndex" json:"token"`
	Platform  string    `gorm:"type:varchar(20)" json:"platform"` // android | ios | web
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}
