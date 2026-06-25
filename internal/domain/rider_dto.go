package domain

type RiderVerificationApplyRequest struct {
	// NID
	NIDNumber  string `json:"nid_number" binding:"required"`
	NIDFileURL string `json:"nid_file_url" binding:"required"`

	// Driving License
	LicenseNumber         string `json:"license_number" binding:"required"`
	DrivingLicenseFileURL string `json:"driving_license_file_url" binding:"required"`

	// Vehicle Info
	VehicleInfoFileURL string `json:"vehicle_info_file_url" binding:"required"`
	VehicleType        string `json:"vehicle_type" binding:"required"`
	VehicleBrand       string `json:"brand" binding:"required"`
	VehicleModel       string `json:"model" binding:"required"`
	VehiclePlateNumber string `json:"plate_number" binding:"required"`
	FuelType           string `json:"fuel_type"`
}

type UpdateRiderProfileRequest struct {
	IsOnline    *bool  `json:"is_online"`
	VehicleType string `json:"vehicle_type"`
	Brand       string `json:"brand"`
	Model       string `json:"model"`
	PlateNumber string `json:"plate_number"`
	FuelType    string `json:"fuel_type"`
}

// UpdateRiderLocationRequest is the REST fallback to the WS UPDATE_LOCATION
// message, for clients that can't maintain a live WS connection.
type UpdateRiderLocationRequest struct {
	Lat     float64 `json:"lat" binding:"required"`
	Lng     float64 `json:"lng" binding:"required"`
	Speed   float64 `json:"speed"`
	Heading float64 `json:"heading"`
	OrderID string  `json:"order_id"`
}

type RiderProfileResponse struct {
	RiderID            string             `json:"rider_id"`
	UserID             string             `json:"user_id"`
	Name               string             `json:"name"`
	Phone              string             `json:"phone"`
	Email              string             `json:"email"`
	ProfilePhoto       string             `json:"profile_photo"`
	IsOnline           bool               `json:"is_online"`
	Status             string             `json:"status"`
	Rating             float64            `json:"rating"`
	TotalDeliveries    int                `json:"total_deliveries"`
	WalletBalance      float64            `json:"wallet_balance"`
	TotalEarnings      float64            `json:"total_earnings"`
	VerificationStatus string             `json:"verification_status"`
	Role               string             `json:"role"`
	Vehicle            *VehicleProfileDTO `json:"vehicle,omitempty"`
}

type VehicleProfileDTO struct {
	Type        string `json:"type"`
	Brand       string `json:"brand"`
	Model       string `json:"model"`
	PlateNumber string `json:"plate_number"`
	FuelType    string `json:"fuel_type"`
}

func MapToRiderProfileResponse(rider *Rider) *RiderProfileResponse {
	if rider == nil {
		return nil
	}

	resp := &RiderProfileResponse{
		RiderID:         rider.ID.String(),
		UserID:          rider.UserID.String(),
		IsOnline:        rider.IsOnline,
		Status:          rider.Status,
		Rating:          rider.Rating,
		TotalDeliveries: rider.TotalDeliveries,
		WalletBalance:   rider.WalletBalance,
		TotalEarnings:   rider.TotalEarnings,
	}

	if rider.User != nil {
		resp.Name = rider.User.Name
		resp.Phone = rider.User.Phone
		resp.Email = rider.User.Email
		resp.ProfilePhoto = rider.User.ProfilePhoto
		resp.VerificationStatus = rider.User.VerificationStatus
		resp.Role = string(rider.User.Role)
	}

	if len(rider.Vehicles) > 0 {
		v := rider.Vehicles[0]
		resp.Vehicle = &VehicleProfileDTO{
			Type:        v.Type,
			Brand:       v.Brand,
			Model:       v.Model,
			PlateNumber: v.PlateNumber,
			FuelType:    v.FuelType,
		}
	}

	return resp
}
