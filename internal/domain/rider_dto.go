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
	VehicleBrand       string `json:"vehicle_brand" binding:"required"`
	VehicleModel       string `json:"vehicle_model" binding:"required"`
	VehiclePlateNumber string `json:"vehicle_plate_number" binding:"required"`
}

type VerifyDeliveryOTPRequest struct {
	OTP string `json:"otp" binding:"required,len=4"`
}
