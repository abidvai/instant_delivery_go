package service

import (
	"errors"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
)

type RiderService struct {
	riderRepo repository.RiderRepo // interface
	userRepo  repository.UserRepo  // interface
}

func NewRiderService(riderRepo repository.RiderRepo, userRepo repository.UserRepo) *RiderService {
	return &RiderService{riderRepo: riderRepo, userRepo: userRepo}
}

func (s *RiderService) ApplyVerification(userID string, req *domain.RiderVerificationApplyRequest) error {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return errors.New("user not found")
	}
	if string(user.Role) != string(domain.RoleRider) {
		return errors.New("only riders can apply for verification")
	}

	rider, err := s.riderRepo.GetRiderByUserID(userID)
	if err != nil {
		return err
	}
	if rider == nil {
		rider = &domain.Rider{
			UserID:   user.ID,
			Status:   "offline",
			IsOnline: false,
		}
		if err = s.riderRepo.CreateRider(rider); err != nil {
			return errors.New("failed to create rider record: " + err.Error())
		}
	}

	vehicle := &domain.Vehicle{
		RiderID:     rider.ID,
		Type:        req.VehicleType,
		Brand:       req.VehicleBrand,
		Model:       req.VehicleModel,
		PlateNumber: req.VehiclePlateNumber,
		Status:      "active",
	}
	if err = s.riderRepo.CreateVehicle(vehicle); err != nil {
		return errors.New("failed to create vehicle record: " + err.Error())
	}

	docs := []domain.UserDocument{
		{UserID: user.ID, Type: "NID", FileURL: req.NIDFileURL, Note: req.NIDNumber, Status: "pending"},
		{UserID: user.ID, Type: "DrivingLicense", FileURL: req.DrivingLicenseFileURL, Note: req.LicenseNumber, Status: "pending"},
		{UserID: user.ID, Type: "VehicleInfo", FileURL: req.VehicleInfoFileURL, Status: "pending"},
	}
	for _, doc := range docs {
		if err = s.userRepo.CreateUserDocument(&doc); err != nil {
			return errors.New("failed to create document record: " + err.Error())
		}
	}

	user.VerificationStatus = "pending"
	if err = s.userRepo.UpdateUser(user); err != nil {
		return errors.New("failed to update user verification status: " + err.Error())
	}
	return nil
}
