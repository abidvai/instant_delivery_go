package domain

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
	PaymentMethod   string  `json:"payment_method" binding:"required,oneof=COD digital"`
}

// VerifyDeliveryOTPRequest is submitted by the rider to confirm delivery.
type VerifyDeliveryOTPRequest struct {
	OTP string `json:"otp" binding:"required,len=4"`
}
