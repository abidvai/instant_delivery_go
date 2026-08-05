package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/cache"
	ws "instant_delivery_go/internal/websocket"
)

const riderProfileCacheTTL = 10 * time.Minute

func riderProfileCacheKey(userID string) string {
	return "rider:profile:" + userID
}

type RiderService struct {
	riderRepo  repository.RiderRepo   // interface
	userRepo   repository.UserRepo    // interface
	orderRepo  repository.OrderRepo   // interface
	configRepo repository.ConfigRepo  // interface
	hub        *ws.Hub
}

func NewRiderService(riderRepo repository.RiderRepo, userRepo repository.UserRepo, orderRepo repository.OrderRepo, configRepo repository.ConfigRepo, hub *ws.Hub) *RiderService {
	return &RiderService{riderRepo: riderRepo, userRepo: userRepo, orderRepo: orderRepo, configRepo: configRepo, hub: hub}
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
	if v, ok := cache.Get[domain.Rider](riderProfileCacheKey(userID)); ok {
		return v, nil
	}
	rider, err := s.riderRepo.GetRiderByUserID(userID)
	if err != nil {
		return nil, err
	}
	if rider == nil {
		return nil, errors.New("rider profile not found")
	}
	cache.Set(riderProfileCacheKey(userID), rider, riderProfileCacheTTL)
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
			// Starts (or restarts) the idle-time clock used for the batch
			// assignment fairness bonus — see domain.Rider.BecameIdleAt.
			rider.BecameIdleAt = time.Now().UTC()
		} else {
			rider.Status = "offline"
		}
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

	cache.Delete(riderProfileCacheKey(userID))
	return rider, nil
}

// UpdateLocation is the REST counterpart to the WS UPDATE_LOCATION message —
// same effect, for clients that can't maintain a WS connection (backgrounded
// app, flaky network). Shares the exact same repository methods as the WS
// handler (internal/websocket/client.go), so the two transports can never
// drift on what a location update actually does.
func (s *RiderService) UpdateLocation(riderUserID string, req *domain.UpdateRiderLocationRequest) error {
	if err := s.riderRepo.UpdateLocation(riderUserID, req.Lat, req.Lng); err != nil {
		return err
	}

	if req.OrderID == "" {
		return nil
	}

	if err := s.orderRepo.AppendRiderLocationHistory(req.OrderID, riderUserID, req.Lat, req.Lng, req.Speed, req.Heading); err != nil {
		fmt.Printf("[WARN] UpdateLocation: AppendRiderLocationHistory error: %v\n", err)
	}

	customerID, err := s.orderRepo.GetOrderCustomerID(req.OrderID)
	if err != nil || customerID == "" {
		return nil
	}
	wsPayload := map[string]interface{}{
		"lat":      req.Lat,
		"lng":      req.Lng,
		"order_id": req.OrderID,
		"speed":    req.Speed,
		"heading":  req.Heading,
	}
	// Attach ETA so the customer app can show a live countdown without a
	// separate GetOrderDetail call on every location tick.
	if order, err := s.orderRepo.GetOrderByID(req.OrderID); err == nil && order != nil {
		speedStr, _ := s.configRepo.GetConfig(domain.ConfigAvgSpeedKmh)
		kmh, _ := strconv.ParseFloat(speedStr, 64)
		if kmh <= 0 {
			kmh = 20
		}
		rLat, rLng := req.Lat, req.Lng
		if order.Status == "CLAIMED" {
			toPickup := haversineKm(rLat, rLng, order.PickupLat, order.PickupLng)
			toDrop := haversineKm(order.PickupLat, order.PickupLng, order.DropLat, order.DropLng)
			wsPayload["eta_pickup_minutes"] = int(math.Ceil(toPickup / kmh * 60))
			wsPayload["eta_delivery_minutes"] = int(math.Ceil((toPickup + toDrop) / kmh * 60))
		} else if order.Status == "PICKED_UP" {
			toDrop := haversineKm(rLat, rLng, order.DropLat, order.DropLng)
			wsPayload["eta_delivery_minutes"] = int(math.Ceil(toDrop / kmh * 60))
		}
	}
	payload, _ := json.Marshal(wsPayload)
	s.hub.SendToUser(customerID, ws.Message{Type: "RIDER_LOCATION_UPDATE", Payload: payload})
	return nil
}

// SetOnlineStatus lets a rider manually go online or offline.
// Verified riders only — unverified riders cannot go online.
func (s *RiderService) SetOnlineStatus(userID string, online bool) error {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil || user == nil {
		return errors.New("user not found")
	}
	if user.VerificationStatus != "verified" {
		return errors.New("only verified riders can go online")
	}
	if !online {
		rider, err := s.riderRepo.GetRiderByUserID(userID)
		if err == nil {
			hasActive, _ := s.riderRepo.HasActiveOrders(rider.ID)
			if hasActive {
				return errors.New("cannot go offline while you have active orders")
			}
		}
	}
	if err := s.riderRepo.SetOnlineStatus(userID, online); err != nil {
		return err
	}
	cache.Delete(riderProfileCacheKey(userID))
	return nil
}

// GetMyDocuments returns all documents submitted by this rider with their current statuses.
func (s *RiderService) GetMyDocuments(userID string) ([]domain.RiderDocument, error) {
	return s.userRepo.GetRiderDocumentsByUserID(userID)
}

// ReuploadDocument lets a rider update a rejected document's file URL and
// resets its status to "pending" for admin re-review.
func (s *RiderService) ReuploadDocument(userID, docID string, req *domain.ReuploadDocumentRequest) error {
	doc, err := s.userRepo.GetRiderDocument(docID)
	if err != nil {
		return err
	}
	if doc == nil {
		return errors.New("document not found")
	}
	if doc.UserID.String() != userID {
		return errors.New("you do not own this document")
	}
	if doc.Status == "approved" {
		return errors.New("approved documents cannot be re-uploaded")
	}
	doc.FileURL = req.FileURL
	if req.DocumentNumber != "" {
		doc.DocumentNumber = req.DocumentNumber
	}
	doc.Status = "pending"
	return s.userRepo.UpdateRiderDocument(doc)
}
