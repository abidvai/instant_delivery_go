package service

import (
	"errors"
	"strings"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	ws "instant_delivery_go/internal/websocket"
)

type RiderService struct {
	riderRepo repository.RiderRepo // interface
	userRepo  repository.UserRepo  // interface
	hub       *ws.Hub
}

func NewRiderService(riderRepo repository.RiderRepo, userRepo repository.UserRepo, hub *ws.Hub) *RiderService {
	return &RiderService{riderRepo: riderRepo, userRepo: userRepo, hub: hub}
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
	if user.VerificationStatus == "verified" {
		return errors.New("rider is already verified")
	}
	if user.VerificationStatus == "pending" {
		return errors.New("verification application is already pending review")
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
		FuelType:    req.FuelType,
		Status:      "active",
	}
	if err = s.riderRepo.CreateVehicle(vehicle); err != nil {
		errMsg := err.Error()
		if strings.Contains(errMsg, "duplicate key") || strings.Contains(errMsg, "unique constraint") {
			return errors.New("vehicle plate number is already registered")
		}
		return errors.New("failed to create vehicle record: " + errMsg)
	}

	docs := []domain.RiderDocument{
		{UserID: user.ID, Type: "NID", FileURL: req.NIDFileURL, DocumentNumber: req.NIDNumber, Status: "pending"},
		{UserID: user.ID, Type: "DrivingLicense", FileURL: req.DrivingLicenseFileURL, DocumentNumber: req.LicenseNumber, Status: "pending"},
		{UserID: user.ID, Type: "VehicleInfo", FileURL: req.VehicleInfoFileURL, Status: "pending"},
	}
	for _, doc := range docs {
		if err = s.userRepo.CreateRiderDocument(&doc); err != nil {
			return errors.New("failed to create document record: " + err.Error())
		}
	}

	user.VerificationStatus = "pending"
	if err = s.userRepo.UpdateUser(user); err != nil {
		return errors.New("failed to update user verification status: " + err.Error())
	}
	return nil
}

func (s *RiderService) GetRiderProfile(userID string) (*domain.Rider, error) {
	rider, err := s.riderRepo.GetRiderByUserID(userID)
	if err != nil {
		return nil, err
	}
	if rider == nil {
		return nil, errors.New("rider profile not found")
	}
	return rider, nil
}

func (s *RiderService) UpdateRiderProfile(userID string, req *domain.UpdateRiderProfileRequest) (*domain.Rider, error) {
	rider, err := s.riderRepo.GetRiderByUserID(userID)
	if err != nil {
		return nil, err
	}
	if rider == nil {
		return nil, errors.New("rider profile not found")
	}

	// 1. Update online status
	if req.IsOnline != nil {
		if !*req.IsOnline {
			hasActive, err := s.riderRepo.HasActiveOrders(rider.ID)
			if err != nil {
				return nil, err
			}
			if hasActive {
				return nil, errors.New("cannot go offline while you have active orders in progress")
			}
		}

		rider.IsOnline = *req.IsOnline
		if *req.IsOnline {
			rider.Status = "online"
		} else {
			rider.Status = "offline"
		}
		// Sync with WebSocket hub
		s.hub.SetRiderOnlineStatus(userID, *req.IsOnline)
	}

	// 2. Update vehicle details
	if req.VehicleType != "" || req.Brand != "" || req.Model != "" || req.PlateNumber != "" || req.FuelType != "" {
		if len(rider.Vehicles) == 0 {
			newVehicle := &domain.Vehicle{
				RiderID:     rider.ID,
				Type:        req.VehicleType,
				Brand:       req.Brand,
				Model:       req.Model,
				PlateNumber: req.PlateNumber,
				FuelType:    req.FuelType,
				Status:      "active",
			}
			if err := s.riderRepo.CreateVehicle(newVehicle); err != nil {
				if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
					return nil, errors.New("vehicle plate number is already registered")
				}
				return nil, errors.New("failed to create vehicle: " + err.Error())
			}
			rider.Vehicles = append(rider.Vehicles, *newVehicle)
		} else {
			v := &rider.Vehicles[0]
			if req.VehicleType != "" {
				v.Type = req.VehicleType
			}
			if req.Brand != "" {
				v.Brand = req.Brand
			}
			if req.Model != "" {
				v.Model = req.Model
			}
			if req.PlateNumber != "" {
				v.PlateNumber = req.PlateNumber
			}
			if req.FuelType != "" {
				v.FuelType = req.FuelType
			}
			if err := s.riderRepo.UpdateVehicle(v); err != nil {
				if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
					return nil, errors.New("vehicle plate number is already registered")
				}
				return nil, errors.New("failed to update vehicle: " + err.Error())
			}
		}
	}

	if err := s.riderRepo.UpdateRider(rider); err != nil {
		return nil, errors.New("failed to update rider profile: " + err.Error())
	}

	return rider, nil
}

