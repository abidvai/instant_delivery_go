package domain

type UpdateProfileRequest struct {
	Name         string `json:"name" binding:"required"`
	ProfilePhoto string `json:"profile_photo"`
}

type UpdateNotificationPreferencesRequest struct {
	OrderUpdates bool `json:"order_updates"`
	Promotions   bool `json:"promotions"`
	SMSAlerts    bool `json:"sms_alerts"`
}

type UpdatePaymentMethodRequest struct {
	PreferredPaymentMethod string `json:"preferred_payment_method" binding:"required,oneof=COD SSLCOMMERZ"`
}

// AddressRequest is used for both creating and updating addresses.
type AddressRequest struct {
	Label       string  `json:"label" binding:"required"`
	AddressLine string  `json:"address_line"`
	Area        string  `json:"area"`
	City        string  `json:"city"`
	Latitude    float64 `json:"latitude" binding:"required"`
	Longitude   float64 `json:"longitude" binding:"required"`
	IsDefault   bool    `json:"is_default"`
}

// ReuploadDocumentRequest lets a rider update a rejected document.
type ReuploadDocumentRequest struct {
	FileURL        string `json:"file_url" binding:"required"`
	DocumentNumber string `json:"document_number"`
}

type DocumentReviewRequest struct {
	Status string `json:"status" binding:"required,oneof=approved rejected"`
}

type VerifyRiderRequest struct {
	Status string `json:"status" binding:"required,oneof=verified rejected"`
}

// UpdateUserStatusRequest is submitted by an admin to suspend/reactivate a
// user account (any role — customer, rider, or admin).
type UpdateUserStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active suspended"`
}

// UserListResponse is the paginated admin user list — Users is []User
// (Password already excluded via its own json:"-" tag).
type UserListResponse struct {
	Users  []User `json:"users"`
	Total  int64  `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}
