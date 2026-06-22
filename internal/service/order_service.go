package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	ws "instant_delivery_go/internal/websocket"
	"instant_delivery_go/pkg/otp"
	"instant_delivery_go/pkg/sms"

	"github.com/google/uuid"
)

type OrderService struct {
	orderRepo  repository.OrderRepo  // interface
	userRepo   repository.UserRepo   // interface
	configRepo repository.ConfigRepo // interface
	routeRepo  repository.RouteRepo  // interface
	hub        *ws.Hub
}

func NewOrderService(orderRepo repository.OrderRepo, userRepo repository.UserRepo, configRepo repository.ConfigRepo, routeRepo repository.RouteRepo, hub *ws.Hub) *OrderService {
	return &OrderService{orderRepo: orderRepo, userRepo: userRepo, configRepo: configRepo, routeRepo: routeRepo, hub: hub}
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
// Enforces:
//  1. Max concurrent orders limit (admin-configurable, default 3)
//  2. Route proximity check: if rider has active orders, the new order's pickup
//     must be within route_proximity_meters of the line segment
//     (rider current position → active delivery destination).
//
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

	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}

	// ── 1. Max concurrent orders limit ──────────────────────────────────────────
	maxStr, _ := s.configRepo.GetConfig(domain.ConfigMaxConcurrentOrders)
	maxOrders, _ := strconv.Atoi(maxStr)
	if maxOrders <= 0 {
		maxOrders = 3 // safe default
	}

	activeCount, err := s.orderRepo.GetActiveOrderCount(rider.ID)
	if err != nil {
		return fmt.Errorf("could not check active orders: %w", err)
	}

	// ── 2. Route proximity check (only when rider has active orders) ───────────
	// rider.CurrentLat/Lng default to 0,0 until the rider's app sends its first
	// UPDATE_LOCATION ws ping — skip the check rather than measure against (0,0).
	if activeCount > 0 && (rider.CurrentLat != 0 || rider.CurrentLng != 0) {
		dropLat, dropLng, found, err := s.orderRepo.GetActiveOrderLocation(rider.ID)
		if err != nil {
			return fmt.Errorf("could not check active route: %w", err)
		}

		if found {
			proxStr, _ := s.configRepo.GetConfig(domain.ConfigRouteProximityMeters)
			maxDist, _ := strconv.ParseFloat(proxStr, 64)
			if maxDist <= 0 {
				maxDist = 500 // safe default
			}

			// Distance from new order's pickup to rider's current route line
			dist := pointToSegmentMeters(
				order.PickupLat, order.PickupLng, // new order pickup point
				rider.CurrentLat, rider.CurrentLng, // rider's current position
				dropLat, dropLng, // rider's active delivery destination
			)
			if dist > maxDist {
				return fmt.Errorf(
					"এই order-এর pickup আপনার বর্তমান route থেকে %.0f মিটার দূরে (সীমা: %.0f মিটার)",
					dist, maxDist,
				)
			}
		}
	}

	// ClaimOrderAtomic re-checks the active-order count itself, inside the same
	// transaction/advisory-lock as the claim, so the limit can't be bypassed by
	// firing concurrent claim requests (the check above is just an early exit).
	if err := s.orderRepo.ClaimOrderAtomic(orderID, rider.ID, maxOrders); err != nil {
		if errors.Is(err, repository.ErrMaxConcurrentOrders) {
			return fmt.Errorf("আপনি সর্বোচ্চ %d টা order একসাথে নিতে পারবেন", maxOrders)
		}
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

	// Send real-time notification to customer
	payloadData := map[string]interface{}{
		"order_id": orderID,
		"rider_id": rider.ID.String(),
	}

	if rider.User != nil {
		payloadData["rider"] = map[string]interface{}{
			"name":          rider.User.Name,
			"phone":         rider.User.Phone,
			"profile_photo": rider.User.ProfilePhoto,
			"rating":        rider.Rating,
		}
	}

	if len(rider.Vehicles) > 0 {
		v := rider.Vehicles[0]
		payloadData["vehicle"] = map[string]interface{}{
			"type":         v.Type,
			"brand":        v.Brand,
			"model":        v.Model,
			"plate_number": v.PlateNumber,
		}
	}

	payloadBytes, _ := json.Marshal(payloadData)

	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "ORDER_CLAIMED_BY_RIDER",
		Payload: json.RawMessage(payloadBytes),
	})

	// ── Auto-create / append RouteStops ───────────────────────────────
	s.upsertRouteStops(rider.ID, order)

	s.broadcastOrderClaimed(orderID)
	return nil
}

// GetRiderActiveRoute returns the rider's current active route with all stops.
func (s *OrderService) GetRiderActiveRoute(riderUserID string) (*domain.Route, error) {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return nil, errors.New("invalid rider ID")
	}
	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return nil, errors.New("rider profile not found")
	}
	route, err := s.routeRepo.GetActiveRoute(rider.ID)
	if err != nil {
		return nil, err
	}
	if route == nil {
		return nil, errors.New("no active route found")
	}
	// Reload with ordered stops
	return s.routeRepo.GetRouteWithStops(route.ID)
}

// ArriveAtStop marks a specific stop as ARRIVED.
func (s *OrderService) ArriveAtStop(riderUserID string, stopID string) error {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}
	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return errors.New("rider profile not found")
	}
	stopUUID, err := uuid.Parse(stopID)
	if err != nil {
		return errors.New("invalid stop ID")
	}
	return s.routeRepo.ArriveAtStop(stopUUID, rider.ID)
}

// upsertRouteStops creates a Route if none exists, then appends PICKUP + DROP stops.
// Called automatically after a successful ClaimOrder.
func (s *OrderService) upsertRouteStops(riderID uuid.UUID, order *domain.Order) {
	// Get or create active route
	route, err := s.routeRepo.GetActiveRoute(riderID)
	if err != nil {
		fmt.Printf("[WARN] upsertRouteStops: GetActiveRoute error: %v\n", err)
		return
	}
	if route == nil {
		route = &domain.Route{
			RiderID: riderID,
			Status:  "ACTIVE",
		}
		if err := s.routeRepo.CreateRoute(route); err != nil {
			fmt.Printf("[WARN] upsertRouteStops: CreateRoute error: %v\n", err)
			return
		}
	}

	// Get next sequence number
	nextSeq, err := s.routeRepo.GetNextSequence(route.ID)
	if err != nil {
		fmt.Printf("[WARN] upsertRouteStops: GetNextSequence error: %v\n", err)
		return
	}

	// Append PICKUP and DROP stops for the newly claimed order
	stops := []domain.RouteStop{
		{
			RouteID:  route.ID,
			OrderID:  order.ID,
			Type:     "PICKUP",
			Lat:      order.PickupLat,
			Lng:      order.PickupLng,
			Sequence: nextSeq,
			Status:   "PENDING",
		},
		{
			RouteID:  route.ID,
			OrderID:  order.ID,
			Type:     "DROP",
			Lat:      order.DropLat,
			Lng:      order.DropLng,
			Sequence: nextSeq + 1,
			Status:   "PENDING",
		},
	}
	if err := s.routeRepo.AddRouteStops(stops); err != nil {
		fmt.Printf("[WARN] upsertRouteStops: AddRouteStops error: %v\n", err)
	}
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

	// Keep the rider's RouteStops in sync with the OTP-based pickup flow.
	if err := s.routeRepo.MarkStopArrivedByOrder(order.ID, "PICKUP"); err != nil {
		fmt.Printf("[WARN] ConfirmPickup: MarkStopArrivedByOrder error: %v\n", err)
	}

	// Notify customer in real-time
	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "ORDER_PICKED_UP",
		Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s"}`, orderID)),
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

	// Send real-time notification to customer with the generated OTP code
	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "DELIVERY_OTP_GENERATED",
		Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s","otp":"%s"}`, orderID, code)),
	})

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

	// Increment rider's total deliveries count
	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err == nil && rider != nil {
		rider.TotalDeliveries++
		_ = s.orderRepo.UpdateRider(rider)

		// Keep RouteStops in sync with the OTP-based delivery flow, and close out
		// the rider's Route once they have no other active orders — otherwise it
		// stays ACTIVE forever and keeps accumulating stops from future claims.
		if err := s.routeRepo.MarkStopArrivedByOrder(order.ID, "DROP"); err != nil {
			fmt.Printf("[WARN] VerifyDeliveryOTP: MarkStopArrivedByOrder error: %v\n", err)
		}
		if remaining, cErr := s.orderRepo.GetActiveOrderCount(rider.ID); cErr == nil && remaining == 0 {
			if route, rErr := s.routeRepo.GetActiveRoute(rider.ID); rErr == nil && route != nil {
				if err := s.routeRepo.CompleteRoute(route.ID); err != nil {
					fmt.Printf("[WARN] VerifyDeliveryOTP: CompleteRoute error: %v\n", err)
				}
			}
		}
	}
	_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
		OrderID:   order.ID,
		EventType: "DELIVERED",
		ActorID:   &riderUUID,
		ActorType: "rider",
		Note:      "Delivery confirmed via OTP verification.",
	})

	// Notify customer in real-time
	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "ORDER_DELIVERED",
		Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s"}`, orderID)),
	})
	return nil
}

// ─── Private broadcast helpers ────────────────────────────────────────────────

type newOrderPayload struct {
	OrderID     string  `json:"order_id"`
	PickupLat   float64 `json:"pickup_lat"`
	PickupLng   float64 `json:"pickup_lng"`
	DropLat     float64 `json:"drop_lat"`
	DropLng     float64 `json:"drop_lng"`
	ParcelType  string  `json:"parcel_type"`
	Weight      float64 `json:"weight"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
}

type orderClaimedPayload struct {
	OrderID string `json:"order_id"`
}

func (s *OrderService) broadcastNewOrder(order *domain.Order) {
	payload, _ := json.Marshal(newOrderPayload{
		OrderID:     order.ID.String(),
		PickupLat:   order.PickupLat,
		PickupLng:   order.PickupLng,
		DropLat:     order.DropLat,
		DropLng:     order.DropLng,
		ParcelType:  order.ParcelType,
		Weight:      order.Weight,
		Description: order.Description,
		Price:       order.FinalPrice,
	})
	s.hub.BroadcastToRiders(ws.Message{Type: "NEW_ORDER", Payload: payload})
}

func (s *OrderService) broadcastOrderClaimed(orderID string) {
	payload, _ := json.Marshal(orderClaimedPayload{OrderID: orderID})
	s.hub.BroadcastToRiders(ws.Message{Type: "ORDER_CLAIMED", Payload: payload})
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

func (s *OrderService) RateRider(customerUserID string, orderID string, req *domain.RateRiderRequest) error {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}

	// 1. Verify that only the Customer who created this order can rate it.
	if order.CustomerID.String() != customerUserID {
		return errors.New("only the customer who placed this order can rate the rider")
	}

	// 2. Verify that the order status is DELIVERED.
	if order.Status != "DELIVERED" {
		return fmt.Errorf("order is in '%s' state; you can only rate riders for DELIVERED orders", order.Status)
	}

	// 3. Verify that the order has not been rated yet.
	if order.RiderRating != nil {
		return errors.New("you have already rated the rider for this order")
	}

	// 4. Retrieve the OrderClaim to find which rider delivered the order.
	claim, err := s.orderRepo.GetOrderClaimByOrderID(orderID)
	if err != nil || claim == nil {
		return errors.New("no claim record found for this order")
	}

	// 5. Update the Order record with the rating and review.
	order.RiderRating = &req.Rating
	order.RiderReview = req.Review
	if err := s.orderRepo.SaveOrder(order); err != nil {
		return errors.New("failed to save order rating: " + err.Error())
	}

	// 6. Recalculate rider's average rating and update rider profile.
	avgRating, err := s.orderRepo.CalculateRiderAverageRating(claim.RiderID)
	if err == nil {
		rider, err := s.orderRepo.GetRiderByID(claim.RiderID)
		if err == nil && rider != nil {
			rider.Rating = avgRating
			_ = s.orderRepo.UpdateRider(rider)
		}
	}

	return nil
}

// GetOrderDetail returns the live status of a single order for the customer who
// placed it — a REST fallback for when the customer's WS connection missed an
// update or the app was restarted mid-delivery.
func (s *OrderService) GetOrderDetail(customerUserID string, orderID string) (*domain.OrderHistoryItemDTO, error) {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil {
		return nil, err
	}
	if order == nil || order.CustomerID.String() != customerUserID {
		return nil, errors.New("order not found")
	}

	item := &domain.OrderHistoryItemDTO{
		OrderID:       order.ID.String(),
		Status:        order.Status,
		Price:         order.Price,
		FinalPrice:    order.FinalPrice,
		ParcelType:    order.ParcelType,
		Weight:        order.Weight,
		Description:   order.Description,
		PaymentMethod: order.PaymentMethod,
		PickupLat:     order.PickupLat,
		PickupLng:     order.PickupLng,
		DropLat:       order.DropLat,
		DropLng:       order.DropLng,
		CreatedAt:     order.CreatedAt,
		UpdatedAt:     order.UpdatedAt,
		RiderRating:   order.RiderRating,
		RiderReview:   order.RiderReview,
	}

	if claim, err := s.orderRepo.GetOrderClaimByOrderID(orderID); err == nil && claim != nil {
		if rider, err := s.orderRepo.GetRiderByID(claim.RiderID); err == nil && rider != nil && rider.User != nil {
			item.Partner = &domain.OrderPartnerDTO{
				ID:           rider.ID.String(),
				Name:         rider.User.Name,
				Phone:        rider.User.Phone,
				ProfilePhoto: rider.User.ProfilePhoto,
				Rating:       rider.Rating,
			}
		}
	}

	return item, nil
}

func (s *OrderService) GetCustomerOrderHistory(customerUserID string, statusFilter string, limit, offset int) ([]domain.OrderHistoryItemDTO, error) {
	custUUID, err := uuid.Parse(customerUserID)
	if err != nil {
		return nil, errors.New("invalid customer ID")
	}

	var statuses []string
	switch statusFilter {
	case "active":
		statuses = []string{"OPEN", "CLAIMED", "PICKED_UP"}
	case "completed":
		statuses = []string{"DELIVERED"}
	case "":
		// no filter
	default:
		statuses = []string{statusFilter}
	}

	orders, err := s.orderRepo.GetCustomerOrderHistory(custUUID, statuses, limit, offset)
	if err != nil {
		return nil, err
	}

	dtoList := make([]domain.OrderHistoryItemDTO, 0, len(orders))
	for _, o := range orders {
		item := domain.OrderHistoryItemDTO{
			OrderID:       o.ID.String(),
			Status:        o.Status,
			Price:         o.Price,
			FinalPrice:    o.FinalPrice,
			ParcelType:    o.ParcelType,
			Weight:        o.Weight,
			Description:   o.Description,
			PaymentMethod: o.PaymentMethod,
			PickupLat:     o.PickupLat,
			PickupLng:     o.PickupLng,
			DropLat:       o.DropLat,
			DropLng:       o.DropLng,
			CreatedAt:     o.CreatedAt,
			UpdatedAt:     o.UpdatedAt,
			RiderRating:   o.RiderRating,
			RiderReview:   o.RiderReview,
		}

		if o.Claim != nil && o.Claim.Rider != nil && o.Claim.Rider.User != nil {
			item.Partner = &domain.OrderPartnerDTO{
				ID:           o.Claim.Rider.ID.String(),
				Name:         o.Claim.Rider.User.Name,
				Phone:        o.Claim.Rider.User.Phone,
				ProfilePhoto: o.Claim.Rider.User.ProfilePhoto,
				Rating:       o.Claim.Rider.Rating,
			}
		}

		dtoList = append(dtoList, item)
	}

	return dtoList, nil
}

func (s *OrderService) GetRiderOrderHistory(riderUserID string, statusFilter string, limit, offset int) ([]domain.OrderHistoryItemDTO, error) {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return nil, errors.New("invalid rider ID")
	}

	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return nil, errors.New("rider profile not found")
	}

	var statuses []string
	switch statusFilter {
	case "active":
		statuses = []string{"CLAIMED", "PICKED_UP"}
	case "completed":
		statuses = []string{"DELIVERED"}
	case "":
		// no filter
	default:
		statuses = []string{statusFilter}
	}

	orders, err := s.orderRepo.GetRiderOrderHistory(rider.ID, statuses, limit, offset)
	if err != nil {
		return nil, err
	}

	dtoList := make([]domain.OrderHistoryItemDTO, 0, len(orders))
	for _, o := range orders {
		item := domain.OrderHistoryItemDTO{
			OrderID:       o.ID.String(),
			Status:        o.Status,
			Price:         o.Price,
			FinalPrice:    o.FinalPrice,
			ParcelType:    o.ParcelType,
			Weight:        o.Weight,
			Description:   o.Description,
			PaymentMethod: o.PaymentMethod,
			PickupLat:     o.PickupLat,
			PickupLng:     o.PickupLng,
			DropLat:       o.DropLat,
			DropLng:       o.DropLng,
			CreatedAt:     o.CreatedAt,
			UpdatedAt:     o.UpdatedAt,
			RiderRating:   o.RiderRating,
			RiderReview:   o.RiderReview,
		}

		if o.Customer != nil {
			item.Partner = &domain.OrderPartnerDTO{
				ID:           o.Customer.ID.String(),
				Name:         o.Customer.Name,
				Phone:        o.Customer.Phone,
				ProfilePhoto: o.Customer.ProfilePhoto,
			}
		}

		dtoList = append(dtoList, item)
	}

	return dtoList, nil
}

// ─── Geo helpers (pure Go, no PostGIS) ───────────────────────────────────────

const earthRadiusM = 6_371_000.0 // metres

// haversineMeters returns the great-circle distance in metres between two
// WGS-84 lat/lng coordinates.
func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	lat1R := lat1 * math.Pi / 180
	lat2R := lat2 * math.Pi / 180

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1R)*math.Cos(lat2R)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusM * c
}

// pointToSegmentMeters returns the shortest distance (metres) from point P
// to the line segment A→B.
// Uses a flat-earth projection centred on A — accurate for distances < ~50 km.
func pointToSegmentMeters(pLat, pLng, aLat, aLng, bLat, bLng float64) float64 {
	// Convert to approximate metres offsets from A
	metersPerDegLat := earthRadiusM * math.Pi / 180
	metersPerDegLng := metersPerDegLat * math.Cos(aLat*math.Pi/180)

	px := (pLng - aLng) * metersPerDegLng
	py := (pLat - aLat) * metersPerDegLat
	dx := (bLng - aLng) * metersPerDegLng
	dy := (bLat - aLat) * metersPerDegLat

	lenSq := dx*dx + dy*dy
	if lenSq == 0 {
		// A and B are the same point — return distance P→A
		return haversineMeters(pLat, pLng, aLat, aLng)
	}

	// t is the projection parameter clamped to [0,1]
	t := math.Max(0, math.Min(1, (px*dx+py*dy)/lenSq))

	// Closest point on segment
	closestX := t * dx
	closestY := t * dy

	return math.Sqrt((px-closestX)*(px-closestX) + (py-closestY)*(py-closestY))
}
