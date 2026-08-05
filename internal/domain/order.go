package domain

import (
	"time"

	"github.com/google/uuid"
)

type Order struct {
	ID              uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	CustomerID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_id"`
	PickupAddressID *uuid.UUID `gorm:"type:uuid" json:"pickup_address_id"`
	DropAddressID   *uuid.UUID `gorm:"type:uuid" json:"drop_address_id"`
	PickupLat       float64    `gorm:"not null" json:"pickup_lat"`
	PickupLng       float64    `gorm:"not null" json:"pickup_lng"`
	// PickupLocation stores PostGIS POINT for pickup (SRID 4326)
	// Marked read-only so GORM doesn't try to insert empty strings into geometry.
	PickupLocation *string `gorm:"->;type:geometry(POINT,4326)" json:"-"`
	DropLat        float64 `gorm:"not null" json:"drop_lat"`
	DropLng        float64 `gorm:"not null" json:"drop_lng"`
	// DropLocation stores PostGIS POINT for dropoff (SRID 4326)
	// Marked read-only so GORM doesn't try to insert empty strings into geometry.
	DropLocation    *string    `gorm:"->;type:geometry(POINT,4326)" json:"-"`
	ParcelType      string     `gorm:"type:varchar" json:"parcel_type"`
	Weight          float64    `json:"weight"`
	Description     string     `gorm:"type:text" json:"description"`
	Fragile         bool       `gorm:"default:false" json:"fragile"`
	PaymentMethod   string     `gorm:"type:varchar;not null" json:"payment_method"`
	PaymentStatus   string     `gorm:"type:varchar;default:'unpaid'" json:"payment_status"`
	Status          string     `gorm:"type:varchar;default:'OPEN';index" json:"status"`
	DistanceKm      float64    `json:"distance_km"`
	Price           float64    `gorm:"type:decimal(10,2)" json:"price"`
	SurgeMultiplier float64    `gorm:"type:decimal(5,2);default:1.0" json:"surge_multiplier"`
	SurgeZoneID     *uuid.UUID `gorm:"type:uuid" json:"surge_zone_id"`
	PromoID         *uuid.UUID `gorm:"type:uuid" json:"promo_id"`
	DiscountAmount  float64    `gorm:"type:decimal(10,2);default:0" json:"discount_amount"`
	FinalPrice      float64    `gorm:"type:decimal(10,2)" json:"final_price"`
	RiderRating     *float64   `gorm:"type:decimal(3,2)" json:"rider_rating,omitempty"`
	RiderReview     string     `gorm:"type:text" json:"rider_review,omitempty"`
	AssignedAt      *time.Time `gorm:"index" json:"assigned_at,omitempty"`
	CreatedAt       time.Time  `gorm:"autoCreateTime;index" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime" json:"updated_at"`

	Customer      *User       `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	PickupAddress *Address    `gorm:"foreignKey:PickupAddressID" json:"pickup_address,omitempty"`
	DropAddress   *Address    `gorm:"foreignKey:DropAddressID" json:"drop_address,omitempty"`
	Payment       *Payment    `gorm:"foreignKey:OrderID" json:"payment,omitempty"`
	Claim         *OrderClaim `gorm:"foreignKey:OrderID" json:"claim,omitempty"`
}

type OrderClaim struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID   uuid.UUID `gorm:"type:uuid;not null;index" json:"order_id"`
	RiderID   uuid.UUID `gorm:"type:uuid;not null;index" json:"rider_id"`
	Status    string    `gorm:"type:varchar;default:'CLAIMED'" json:"status"`
	ClaimedAt time.Time `gorm:"autoCreateTime" json:"claimed_at"`

	Order *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
	Rider *Rider `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
}

type OrderEvent struct {
	ID        uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"order_id"`
	EventType string     `gorm:"type:varchar;not null" json:"event_type"`
	ActorID   *uuid.UUID `gorm:"type:uuid" json:"actor_id"`
	ActorType string     `gorm:"type:varchar" json:"actor_type"`
	Note      string     `gorm:"type:text" json:"note"`
	CreatedAt time.Time  `gorm:"autoCreateTime" json:"created_at"`

	Order *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

type Route struct {
	ID            uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	RiderID       uuid.UUID `gorm:"type:uuid;not null" json:"rider_id"`
	Status        string    `gorm:"type:varchar;default:'ACTIVE'" json:"status"`
	StartedAt     time.Time `gorm:"autoCreateTime" json:"started_at"`
	EndedAt       time.Time `json:"ended_at"`
	TotalDistance float64   `json:"total_distance"`
	TotalEarnings float64   `gorm:"type:decimal(10,2)" json:"total_earnings"`

	Rider *Rider      `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
	Stops []RouteStop `gorm:"foreignKey:RouteID" json:"stops"`
}

type RouteStop struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	RouteID   uuid.UUID `gorm:"type:uuid;not null" json:"route_id"`
	OrderID   uuid.UUID `gorm:"type:uuid;not null" json:"order_id"`
	Type      string    `gorm:"type:varchar;not null" json:"type"`
	Lat       float64   `gorm:"not null" json:"lat"`
	Lng       float64   `gorm:"not null" json:"lng"`
	Sequence  int       `gorm:"not null" json:"sequence"`
	Status    string    `gorm:"type:varchar;default:'PENDING'" json:"status"`
	ArrivedAt time.Time `json:"arrived_at"`

	Route *Route `gorm:"foreignKey:RouteID" json:"route,omitempty"`
	Order *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

// RouteDistanceRow is the result of a single PostGIS query that computes,
// for one rider, whether they have an active route and the geodesic distance
// from that route to a candidate order's pickup/drop point.
type RouteDistanceRow struct {
	UserID         string  `gorm:"column:user_id"`
	CurrentLat     float64 `gorm:"column:current_lat"`
	CurrentLng     float64 `gorm:"column:current_lng"`
	HasActiveRoute bool    `gorm:"column:has_active_route"`
	// HasLocationFix is false until the rider's app sends its first
	// UPDATE_LOCATION ws ping. PickupDistanceMeters is meaningless (not just
	// "far away") when this is false — check this flag, don't trust a
	// COALESCE(...,0) "0m away" as if it were a real position.
	HasLocationFix bool `gorm:"column:has_location_fix"`
	// DropToDropMeters/PickupToRouteMeters apply to busy riders (route_proximity_meters rule).
	DropToDropMeters    float64 `gorm:"column:drop_to_drop_meters"`
	PickupToRouteMeters float64 `gorm:"column:pickup_to_route_meters"`
	// PickupDistanceMeters applies to idle riders — straight-line distance from
	// their current position to the candidate order's pickup, used for the
	// expanding-radius idle-rider broadcast (no "route" to compare against
	// since they have no active order).
	PickupDistanceMeters float64 `gorm:"column:pickup_distance_meters"`
	// BecameIdleAt is only meaningful when HasActiveRoute is false — used for
	// the idle-time fairness bonus in batch assignment (see assignment.go /
	// OrderService.flushBatch).
	BecameIdleAt time.Time `gorm:"column:became_idle_at"`
}
