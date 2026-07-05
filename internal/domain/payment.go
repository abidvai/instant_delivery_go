package domain

import (
	"time"

	"github.com/google/uuid"
)

// Payment statuses
const (
	PaymentStatusPending   = "PENDING"
	PaymentStatusPaid      = "PAID"
	PaymentStatusFailed    = "FAILED"
	PaymentStatusCancelled = "CANCELLED"
	PaymentStatusCollected = "COLLECTED" // COD: cash collected by rider
)

type Payment struct {
	ID            uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID       uuid.UUID  `gorm:"type:uuid;unique;not null" json:"order_id"`
	Method        string     `gorm:"type:varchar;not null" json:"method"`
	Amount        float64    `gorm:"type:decimal(10,2);not null" json:"amount"`
	Status        string     `gorm:"type:varchar;default:'PENDING'" json:"status"`
	// GatewayTranID is the tran_id we send to SSLCommerz (order_id based). Pointer so
	// COD payments store NULL and don't collide with the unique index on empty strings.
	GatewayTranID *string    `gorm:"type:varchar;uniqueIndex" json:"gateway_tran_id,omitempty"`
	// ValID is SSLCommerz's validation ID returned in IPN/success callback
	ValID         string     `gorm:"type:varchar" json:"val_id,omitempty"`
	GatewayCardType string   `gorm:"type:varchar" json:"gateway_card_type,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	CreatedAt     time.Time  `gorm:"autoCreateTime" json:"created_at"`

	Order *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

type RiderEarning struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	RiderID     uuid.UUID `gorm:"type:uuid;not null" json:"rider_id"`
	OrderID     uuid.UUID `gorm:"type:uuid;unique;not null" json:"order_id"`
	BaseAmount  float64   `gorm:"type:decimal(10,2);not null" json:"base_amount"`
	SurgeBonus  float64   `gorm:"type:decimal(10,2);default:0" json:"surge_bonus"`
	BatchBonus  float64   `gorm:"type:decimal(10,2);default:0" json:"batch_bonus"`
	TipAmount   float64   `gorm:"type:decimal(10,2);default:0" json:"tip_amount"`
	PlatformFee float64   `gorm:"type:decimal(10,2);not null" json:"platform_fee"`
	NetEarnings float64   `gorm:"type:decimal(10,2);not null" json:"net_earnings"`
	Status      string    `gorm:"type:varchar;default:'pending'" json:"status"`
	EarnedAt    time.Time `gorm:"autoCreateTime" json:"earned_at"`

	Rider *Rider `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
	Order *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

type PayoutRequest struct {
	ID            uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	RiderID       uuid.UUID `gorm:"type:uuid;not null" json:"rider_id"`
	Amount        float64   `gorm:"type:decimal(10,2);not null" json:"amount"`
	Method        string    `gorm:"type:varchar;not null" json:"method"`
	AccountNumber string    `gorm:"type:varchar;not null" json:"account_number"`
	Status        string    `gorm:"type:varchar;default:'pending'" json:"status"`
	GatewayRef    string    `gorm:"type:varchar" json:"gateway_ref"`
	FailureReason string    `gorm:"type:varchar" json:"failure_reason"`
	RequestedAt   time.Time `gorm:"autoCreateTime" json:"requested_at"`
	ProcessedAt   time.Time `json:"processed_at"`

	Rider *Rider `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
}
