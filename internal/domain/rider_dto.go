package domain

type RiderVerificationApplyRequest struct {
	NIDFileURL            string `json:"nid_file_url" binding:"required"`
	DrivingLicenseFileURL string `json:"driving_license_file_url" binding:"required"`
	VehicleInfoFileURL    string `json:"vehicle_info_file_url" binding:"required"`

	VehicleType        string `json:"vehicle_type" binding:"required"`
	VehicleBrand       string `json:"vehicle_brand" binding:"required"`
	VehicleModel       string `json:"vehicle_model" binding:"required"`
	VehiclePlateNumber string `json:"vehicle_plate_number" binding:"required"`
}
