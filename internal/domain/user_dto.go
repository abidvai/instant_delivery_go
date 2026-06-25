package domain

type AddressDTO struct {
	Label       string  `json:"label"`
	AddressLine string  `json:"address_line" binding:"required"`
	Area        string  `json:"area"`
	City        string  `json:"city"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	IsDefault   bool    `json:"is_default"`
}

type DocumentDTO struct {
	Type    string `json:"type" binding:"required"`
	FileURL string `json:"file_url" binding:"required"`
}

type UpdateProfileRequest struct {
	Name         string        `json:"name" binding:"required"`
	ProfilePhoto string        `json:"profile_photo"`
	Addresses    []AddressDTO  `json:"addresses"`
	Documents    []DocumentDTO `json:"documents"`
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
