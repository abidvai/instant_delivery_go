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
	IsEmailVerified    bool           `gorm:"default:false" json:"is_email_verified"`
	IsPhoneVerified    bool           `gorm:"default:false" json:"is_phone_verified"`
	VerificationStatus string         `gorm:"type:varchar;default:'unverified'" json:"verification_status"`
	ProfilePhoto       string         `gorm:"type:varchar" json:"profile_photo"`
	Status             string         `gorm:"type:varchar;default:'active'" json:"status"`
	Role               Role           `gorm:"type:varchar;not null" json:"role"`
	CreatedAt          time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt          time.Time      `gorm:"autoUpdateTime" json:"updated_at"`

	Addresses []Address      `gorm:"foreignKey:UserID" json:"addresses"`
	Documents []RiderDocument `gorm:"foreignKey:UserID" json:"documents"`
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
	Location    *string   `gorm:"->;type:geometry(POINT,4326)" json:"location,omitempty"`
	IsDefault   bool      `gorm:"default:false" json:"is_default"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`

	User *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}
