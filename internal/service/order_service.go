package service

import (
	"encoding/json"
	"errors"
	"fmt"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	ws "instant_delivery_go/internal/websocket"
	"instant_delivery_go/pkg/otp"
	"instant_delivery_go/pkg/sms"

	"github.com/google/uuid"
)

type OrderService struct {
	orderRepo repository.OrderRepo // interface
	userRepo  repository.UserRepo  // interface
	hub       *ws.Hub
}

func NewOrderService(orderRepo repository.OrderRepo, userRepo repository.UserRepo, hub *ws.Hub) *OrderService {
	return &OrderService{orderRepo: orderRepo, userRepo: userRepo, hub: hub}
}

// CreateOrder saves a new order and broadcasts it to all online riders.
func (s *OrderService) CreateOrder(customerID string, req *domain.CreateOrderRequest) (*domain.Order, error) {
	custUUID, err := uuid.Parse(customerID)
	if err != nil {
		return nil, errors.New("invalid customer ID")
	}

	order := &domain.Order{
		CustomerID:    custUUID,
		PickupLat:     req.PickupLat,
		PickupLng:     req.PickupLng,
		DropLat:       req.DropLat,
		DropLng:       req.DropLng,
		ParcelType:    req.ParcelType,
		Weight:        req.Weight,
		Description:   req.Description,
		PaymentMethod: req.PaymentMethod,
		Status:        "OPEN",
	}

	if req.PickupAddressID != "" {
		if uid, err := uuid.Parse(req.PickupAddressID); err == nil {
			order.PickupAddressID = &uid
		}
	}
	if req.DropAddressID != "" {
		if uid, err := uuid.Parse(req.DropAddressID); err == nil {
			order.DropAddressID = &uid
		}
	}

	if err := s.orderRepo.CreateOrder(order); err != nil {
		return nil, err
	}

	s.broadcastNewOrder(order)
	return order, nil
}

// ClaimOrder atomically assigns an OPEN order to a rider.
// Uses PostgreSQL SELECT FOR UPDATE SKIP LOCKED — only one rider wins the race.
// On success, ORDER_CLAIMED is broadcast to remove the order from all feeds.
func (s *OrderService) ClaimOrder(riderUserID string, orderID string) error {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}

	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return errors.New("rider profile not found — please complete verification first")
	}

	if err := s.orderRepo.ClaimOrderAtomic(orderID, rider.ID); err != nil {
		return err
	}

	orderUUID, _ := uuid.Parse(orderID)
	_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
		OrderID:   orderUUID,
		EventType: "CLAIMED",
		ActorID:   &riderUUID,
		ActorType: "rider",
		Note:      "Rider claimed the order from the marketplace.",
	})

	s.broadcastOrderClaimed(orderID)
	return nil
}

// ConfirmPickup changes CLAIMED → PICKED_UP. No OTP at this stage.
func (s *OrderService) ConfirmPickup(riderUserID string, orderID string) error {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}
	if order.Status != "CLAIMED" {
		return fmt.Errorf("order is in '%s' state; only CLAIMED orders can be picked up", order.Status)
	}

	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}
	claim, err := s.orderRepo.GetOrderClaimByRiderAndOrder(riderUUID, order.ID)
	if err != nil || claim == nil {
		return errors.New("you are not the assigned rider for this order")
	}

	if err := s.orderRepo.UpdateOrderStatus(orderID, "PICKED_UP"); err != nil {
		return err
	}

	actorUUID := riderUUID
	_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
		OrderID:   order.ID,
		EventType: "PICKED_UP",
		ActorID:   &actorUUID,
		ActorType: "rider",
		Note:      "Rider confirmed parcel pickup.",
	})
	return nil
}

// GenerateDeliveryOTP is called when rider arrives at drop location.
// Generates OTP and sends SMS to customer.
func (s *OrderService) GenerateDeliveryOTP(riderUserID string, orderID string) error {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}
	if order.Status != "PICKED_UP" {
		return fmt.Errorf("order is in '%s' state; OTP can only be generated for PICKED_UP orders", order.Status)
	}

	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}
	claim, err := s.orderRepo.GetOrderClaimByRiderAndOrder(riderUUID, order.ID)
	if err != nil || claim == nil {
		return errors.New("you are not the assigned rider for this order")
	}

	customerPhone, err := s.getCustomerPhone(order)
	if err != nil {
		return fmt.Errorf("could not retrieve customer phone: %w", err)
	}

	code, err := otp.Generate("delivery:" + orderID)
	if err != nil {
		return fmt.Errorf("failed to generate delivery OTP: %w", err)
	}

	message := fmt.Sprintf(
		"[Instant Delivery] Your delivery OTP is: %s\nShare this code with your rider to confirm receipt. Valid for 10 minutes.",
		code,
	)
	if err := sms.Send(customerPhone, message); err != nil {
		fmt.Printf("[WARN] OTP generated for order %s but SMS failed: %v\n", orderID, err)
	}
	return nil
}

// VerifyDeliveryOTP verifies OTP and marks order DELIVERED.
func (s *OrderService) VerifyDeliveryOTP(riderUserID string, orderID string, submittedOTP string) error {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}
	if order.Status != "PICKED_UP" {
		return fmt.Errorf("order is in '%s' state; OTP verification is only valid for PICKED_UP orders", order.Status)
	}

	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}
	claim, err := s.orderRepo.GetOrderClaimByRiderAndOrder(riderUUID, order.ID)
	if err != nil || claim == nil {
		return errors.New("you are not the assigned rider for this order")
	}

	valid, err := otp.Verify("delivery:"+orderID, submittedOTP)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("incorrect OTP — please ask the customer for the correct code")
	}

	if err := s.orderRepo.UpdateOrderStatus(orderID, "DELIVERED"); err != nil {
		return err
	}
	_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
		OrderID:   order.ID,
		EventType: "DELIVERED",
		ActorID:   &riderUUID,
		ActorType: "rider",
		Note:      "Delivery confirmed via OTP verification.",
	})
	return nil
}

// ─── Private broadcast helpers ────────────────────────────────────────────────

type newOrderPayload struct {
	OrderID    string  `json:"order_id"`
	PickupLat  float64 `json:"pickup_lat"`
	PickupLng  float64 `json:"pickup_lng"`
	DropLat    float64 `json:"drop_lat"`
	DropLng    float64 `json:"drop_lng"`
	ParcelType string  `json:"parcel_type"`
	Price      float64 `json:"price"`
}

type orderClaimedPayload struct {
	OrderID string `json:"order_id"`
}

func (s *OrderService) broadcastNewOrder(order *domain.Order) {
	payload, _ := json.Marshal(newOrderPayload{
		OrderID:    order.ID.String(),
		PickupLat:  order.PickupLat,
		PickupLng:  order.PickupLng,
		DropLat:    order.DropLat,
		DropLng:    order.DropLng,
		ParcelType: order.ParcelType,
		Price:      order.FinalPrice,
	})
	s.hub.BroadcastToAll(ws.Message{Type: "NEW_ORDER", Payload: payload})
}

func (s *OrderService) broadcastOrderClaimed(orderID string) {
	payload, _ := json.Marshal(orderClaimedPayload{OrderID: orderID})
	s.hub.BroadcastToAll(ws.Message{Type: "ORDER_CLAIMED", Payload: payload})
}

// ─── Helper ───────────────────────────────────────────────────────────────────

func (s *OrderService) getCustomerPhone(order *domain.Order) (string, error) {
	if order.Customer != nil && order.Customer.Phone != "" {
		return order.Customer.Phone, nil
	}
	customer, err := s.userRepo.GetUserByID(order.CustomerID.String())
	if err != nil || customer == nil {
		return "", errors.New("customer not found")
	}
	return customer.Phone, nil
}
