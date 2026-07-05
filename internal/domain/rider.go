package domain

import (
	"time"

	"github.com/google/uuid"
)

type Rider struct {
	ID              uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID          uuid.UUID `gorm:"type:uuid;unique;not null" json:"user_id"`
	// IsOnline is indexed so "find all online riders" is an index lookup, not a
	// full table scan, regardless of how many total riders are registered.
	IsOnline        bool      `gorm:"default:false;index" json:"is_online"`
	Status          string    `gorm:"type:varchar;default:'offline'" json:"status"`
	CurrentLat      float64   `json:"current_lat"`
	CurrentLng      float64   `json:"current_lng"`
	// CurrentLocation mirrors CurrentLat/CurrentLng as a PostGIS POINT, kept in
	// sync in the same UPDATE_LOCATION write. A GiST index on this column lets
	// Postgres use ST_DWithin to cheaply skip riders that are obviously too far
	// away, instead of computing exact distance for every online rider.
	// `->` (read-only) + pointer: GORM must never write this via a normal
	// Create/Save with the Go zero value — an empty string isn't valid
	// geometry and Postgres rejects the insert. It's only ever set via the
	// explicit gorm.Expr(ST_SetSRID(...)) raw update in the WS location handler.
	CurrentLocation *string   `gorm:"->;type:geometry(POINT,4326)" json:"-"`
	// BecameIdleAt is set whenever the rider goes online, or finishes their
	// last active order, with no other active order — i.e. it tracks "since
	// when has this rider had nothing to do." Used to rank idle riders by
	// wait time in the batch-assignment fairness bonus (see
	// OrderService.flushBatch), so the same rider can't keep winning every
	// order just by being fastest to tap "accept."
	BecameIdleAt    time.Time `json:"became_idle_at"`
	Rating          float64   `gorm:"default:5.0" json:"rating"`
	TotalDeliveries int       `gorm:"default:0" json:"total_deliveries"`
	WalletBalance   float64   `gorm:"type:decimal(10,2);default:0" json:"wallet_balance"`
	TotalEarnings   float64   `gorm:"type:decimal(10,2);default:0" json:"total_earnings"`
	LastActiveAt    time.Time `json:"last_active_at"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updated_at"`

	User      *User            `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Vehicles  []Vehicle        `gorm:"foreignKey:RiderID" json:"vehicles"`
	Locations []RiderLocation  `gorm:"foreignKey:RiderID" json:"locations"`
}

type Vehicle struct {
	ID              uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	RiderID         uuid.UUID `gorm:"type:uuid;not null;index" json:"rider_id"`
	Type            string    `gorm:"type:varchar;not null" json:"type"`
	Brand           string    `gorm:"type:varchar" json:"brand"`
	Model           string    `gorm:"type:varchar" json:"model"`
	PlateNumber     string    `gorm:"type:varchar;unique" json:"plate_number"`
	Capacity        int       `gorm:"not null" json:"capacity"`
	FuelType        string    `gorm:"type:varchar" json:"fuel_type"`
	InsuranceNumber string    `gorm:"type:varchar" json:"insurance_number"`
	LicenseRequired bool      `gorm:"default:false" json:"license_required"`
	Status          string    `gorm:"type:varchar;default:'active'" json:"status"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`

	Rider *Rider `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
}

// RiderLocation is an append-only GPS trail, one row per UPDATE_LOCATION ws
// ping that's tagged with an order_id — i.e. logged only while a rider is
// actively delivering something, not on every idle ping. Used for the admin
// dispute/audit trail (GetOrderLocationHistory); current position lookups
// use the cheaper riders.current_lat/lng/current_location instead.
type RiderLocation struct {
	ID        uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	RiderID   uuid.UUID  `gorm:"type:uuid;not null" json:"rider_id"`
	OrderID   *uuid.UUID `gorm:"type:uuid;index" json:"order_id,omitempty"`
	Lat       float64    `gorm:"not null" json:"lat"`
	Lng       float64    `gorm:"not null" json:"lng"`
	Speed     float64    `json:"speed"`
	Heading   float64    `json:"heading"`
	CreatedAt time.Time  `gorm:"autoCreateTime" json:"created_at"`

	Rider *Rider `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
	Order *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

type RiderDocument struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID         uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"`
	Type           string    `gorm:"type:varchar;not null" json:"type"`
	FileURL        string    `gorm:"type:text;not null" json:"file_url"`
	DocumentNumber string    `gorm:"type:varchar" json:"document_number"` // e.g. NID number, license number
	Status         string    `gorm:"type:varchar;default:'pending'" json:"status"`
	CreatedAt      time.Time `gorm:"autoCreateTime" json:"created_at"`

	User *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}


