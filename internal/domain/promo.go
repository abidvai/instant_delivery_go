package domain

import (
	"time"

	"github.com/google/uuid"
)

type SurgeZone struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ZoneName    string    `gorm:"type:varchar;not null" json:"zone_name"`
	Boundary    string    `gorm:"type:varchar;not null" json:"boundary"`
	Multiplier  float64   `gorm:"type:decimal(5,2);not null" json:"multiplier"`
	Reason      string    `gorm:"type:varchar" json:"reason"`
	ActiveFrom  time.Time `gorm:"not null" json:"active_from"`
	ActiveUntil time.Time `gorm:"not null" json:"active_until"`
	IsActive    bool      `gorm:"default:true" json:"is_active"`
	CreatedBy   uuid.UUID `gorm:"type:uuid" json:"created_by"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`

	Creator *User `gorm:"foreignKey:CreatedBy" json:"creator,omitempty"`
}

type PromoCode struct {
	ID              uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Code            string    `gorm:"type:varchar;unique;not null" json:"code"`
	DiscountType    string    `gorm:"type:varchar;not null" json:"discount_type"`
	DiscountValue   float64   `gorm:"type:decimal(10,2);not null" json:"discount_value"`
	MaxDiscount     float64   `gorm:"type:decimal(10,2)" json:"max_discount"`
	MinOrderValue   float64   `gorm:"type:decimal(10,2);default:0" json:"min_order_value"`
	TotalUses       int       `gorm:"default:0" json:"total_uses"`
	MaxUses         int       `json:"max_uses"`
	MaxUsesPerUser  int       `gorm:"default:1" json:"max_uses_per_user"`
	ValidFrom       time.Time  `gorm:"not null" json:"valid_from"`
	ValidUntil      time.Time  `gorm:"not null" json:"valid_until"`
	IsActive        bool       `gorm:"default:true" json:"is_active"`
	CreatedBy       uuid.UUID  `gorm:"type:uuid" json:"created_by"`
	TargetUserID    *uuid.UUID `gorm:"type:uuid;index" json:"target_user_id,omitempty"`
	CreatedAt       time.Time  `gorm:"autoCreateTime" json:"created_at"`

	Creator    *User `gorm:"foreignKey:CreatedBy" json:"creator,omitempty"`
	TargetUser *User `gorm:"foreignKey:TargetUserID" json:"target_user,omitempty"`
}

type PromoUsage struct {
	ID              uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	PromoID         uuid.UUID `gorm:"type:uuid;not null" json:"promo_id"`
	CustomerID      uuid.UUID `gorm:"type:uuid;not null" json:"customer_id"`
	OrderID         uuid.UUID `gorm:"type:uuid;unique;not null" json:"order_id"`
	DiscountApplied float64   `gorm:"type:decimal(10,2);not null" json:"discount_applied"`
	UsedAt          time.Time `gorm:"autoCreateTime" json:"used_at"`

	Promo    *PromoCode `gorm:"foreignKey:PromoID" json:"promo,omitempty"`
	Customer *User      `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	Order    *Order     `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}
