package domain

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleCustomer  Role = "customer"
	RoleRider     Role = "rider"
	RoleShopOwner Role = "shop_owner"
	RoleAdmin     Role = "admin"
)

type User struct {
	ID                 uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Name               string         `gorm:"type:varchar;not null" json:"name"`
	Phone              string         `gorm:"type:varchar;unique;not null" json:"phone"`
	Email              string         `gorm:"type:varchar;unique" json:"email"`
	Password           string         `gorm:"type:varchar;not null" json:"-"`
	GoogleID           *string        `gorm:"type:varchar;uniqueIndex" json:"google_id,omitempty"`
	IsEmailVerified    bool           `gorm:"default:false" json:"is_email_verified"`
	IsPhoneVerified    bool           `gorm:"default:false" json:"is_phone_verified"`
	VerificationStatus string         `gorm:"type:varchar;default:'unverified'" json:"verification_status"`
	ProfilePhoto       string         `gorm:"type:varchar" json:"profile_photo"`
	Status             string         `gorm:"type:varchar;default:'active'" json:"status"`
	Role               Role           `gorm:"type:varchar;not null" json:"role"`
	CreatedAt          time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt          time.Time      `gorm:"autoUpdateTime" json:"updated_at"`

	Addresses []Address       `gorm:"foreignKey:UserID" json:"addresses,omitempty"`
	Documents []RiderDocument `gorm:"foreignKey:UserID" json:"documents,omitempty"`
}

type Address struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID      uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`
	Label       string    `gorm:"type:varchar" json:"label"`
	AddressLine string    `gorm:"type:text;not null" json:"address_line"`
	Area        string    `gorm:"type:varchar" json:"area"`
	City        string    `gorm:"type:varchar" json:"city"`
	Latitude    float64   `gorm:"not null" json:"latitude"`
	Longitude   float64   `gorm:"not null" json:"longitude"`
	// Location stores PostGIS geometry POINT (SRID 4326), populated from
	// Latitude/Longitude via a raw SQL UPDATE after the row is created (see
	// UserRepository.ReplaceAddresses). `->` (read-only) + pointer: GORM must
	// never write this via a normal Create/Save with the Go zero value — an
	// empty string isn't valid geometry and Postgres rejects the insert.
	Location    *string   `gorm:"->;type:geometry(POINT,4326)" json:"-"`
	IsDefault   bool      `gorm:"default:false" json:"is_default"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`

	User *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// AdminAuditLog records who (which admin) did what, to what, and the
// before/after values — accountability for admin actions like verifying a
// rider, suspending a user, or changing a system config. Distinct from
// OrderEvent (an order's own lifecycle) and the rider GPS trail (movement
// history) — this is specifically about *admin* actions.
type AdminAuditLog struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	AdminID     uuid.UUID `gorm:"type:uuid;not null;index" json:"admin_id"`
	Action      string    `gorm:"type:varchar;not null;index" json:"action"`
	TargetType  string    `gorm:"type:varchar" json:"target_type"`
	TargetID    string    `gorm:"type:varchar;index" json:"target_id"`
	BeforeValue string    `gorm:"type:text" json:"before_value,omitempty"`
	AfterValue  string    `gorm:"type:text" json:"after_value,omitempty"`
	Note        string    `gorm:"type:text" json:"note,omitempty"`
	CreatedAt   time.Time `gorm:"autoCreateTime;index" json:"created_at"`

	Admin *User `gorm:"foreignKey:AdminID" json:"admin,omitempty"`
}

// Known AdminAuditLog.Action values.
const (
	AuditActionReviewDocument  = "review_document"
	AuditActionVerifyRider     = "verify_rider"
	AuditActionUpdateUserStatus = "update_user_status"
	AuditActionUpdateConfig    = "update_config"
)
