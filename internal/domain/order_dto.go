package domain

import "time"

// CreateOrderRequest is submitted by a customer to create a new delivery order.
type CreateOrderRequest struct {
	PickupAddressID string  `json:"pickup_address_id"` // optional — saved address ID
	DropAddressID   string  `json:"drop_address_id"`   // optional — saved address ID
	PickupLat       float64 `json:"pickup_lat" binding:"required"`
	PickupLng       float64 `json:"pickup_lng" binding:"required"`
	DropLat         float64 `json:"drop_lat" binding:"required"`
	DropLng         float64 `json:"drop_lng" binding:"required"`
	ParcelType      string  `json:"parcel_type" binding:"required"`
	Weight          float64 `json:"weight"`
	Description     string  `json:"description"`
	Fragile         bool    `json:"fragile"`
	PaymentMethod   string  `json:"payment_method" binding:"required,oneof=COD SSLCOMMERZ"`
	PromoCode       string  `json:"promo_code"`
}

// VerifyDeliveryOTPRequest is submitted by the rider to confirm delivery.
type VerifyDeliveryOTPRequest struct {
	OTP string `json:"otp" binding:"required,len=4"`
}

type RateRiderRequest struct {
	Rating float64 `json:"rating" binding:"required,min=1,max=5"`
	Review string  `json:"review"`
}

type OrderHistoryItemDTO struct {
	OrderID            string            `json:"order_id"`
	Status             string            `json:"status"`
	Price              float64           `json:"price"`
	FinalPrice         float64           `json:"final_price"`
	ParcelType         string            `json:"parcel_type"`
	Weight             float64           `json:"weight"`
	Description        string            `json:"description"`
	Fragile            bool              `json:"fragile"`
	PaymentMethod      string            `json:"payment_method"`
	PickupLat          float64           `json:"pickup_lat"`
	PickupLng          float64           `json:"pickup_lng"`
	DropLat            float64           `json:"drop_lat"`
	DropLng            float64           `json:"drop_lng"`
	AssignedAt         *time.Time        `json:"assigned_at,omitempty"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
	RiderRating        *float64          `json:"rider_rating,omitempty"`
	RiderReview        string            `json:"rider_review,omitempty"`
	ETAPickupMinutes   *int              `json:"eta_pickup_minutes,omitempty"`
	ETADeliveryMinutes *int              `json:"eta_delivery_minutes,omitempty"`
	Rider              *OrderRiderDTO    `json:"rider,omitempty"`
	Customer           *OrderCustomerDTO `json:"customer,omitempty"`
	DeliveryOtp        string            `json:"delivery_otp,omitempty"`
}

// OrderRiderDTO — populated in customer-facing responses when a rider is assigned.
type OrderRiderDTO struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Phone        string             `json:"phone"`
	ProfilePhoto string             `json:"profile_photo"`
	Rating       float64            `json:"rating,omitempty"`
	VehicleType  string             `json:"vehicle_type,omitempty"`
	Vehicle      *VehicleProfileDTO `json:"vehicle,omitempty"`
	CurrentLat   float64            `json:"current_lat,omitempty"`
	CurrentLng   float64            `json:"current_lng,omitempty"`
}

// OrderCustomerDTO — populated in rider-facing responses.
type OrderCustomerDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	ProfilePhoto string `json:"profile_photo"`
}

// RiderLocationDTO is a minimal, frequently-pollable payload for live rider
// tracking — used as a fallback when the WS RIDER_LOCATION_UPDATE feed is
// unavailable (flaky network, reconnecting), without the cost of fetching
// the full order/rider objects on every poll.
type RiderLocationDTO struct {
	Lat          float64   `json:"lat"`
	Lng          float64   `json:"lng"`
	LastActiveAt time.Time `json:"last_active_at"`
}

// RiderLocationHistoryPointDTO is one point in an order's GPS trail — the
// admin dispute/audit view (GetOrderLocationHistory).
type RiderLocationHistoryPointDTO struct {
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Speed     float64   `json:"speed,omitempty"`
	Heading   float64   `json:"heading,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
