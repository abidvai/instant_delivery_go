package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	ws "instant_delivery_go/internal/websocket"
	"instant_delivery_go/pkg/cache"
	"instant_delivery_go/pkg/otp"
	sharedredis "instant_delivery_go/pkg/redis"

	"instant_delivery_go/pkg/osrm"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const orderHistoryCacheTTL = 2 * time.Minute

func customerHistoryCacheKey(userID, status string, limit, offset int) string {
	return fmt.Sprintf("order-history:customer:%s:%s:%d:%d", userID, status, limit, offset)
}

func riderHistoryCacheKey(userID, status string, limit, offset int) string {
	return fmt.Sprintf("order-history:rider:%s:%s:%d:%d", userID, status, limit, offset)
}

func invalidateCustomerHistory(userID string) {
	cache.Delete(
		customerHistoryCacheKey(userID, "active", 10, 0),
		customerHistoryCacheKey(userID, "completed", 10, 0),
		customerHistoryCacheKey(userID, "", 10, 0),
		customerHistoryCacheKey(userID, "active", 20, 0),
		customerHistoryCacheKey(userID, "completed", 20, 0),
	)
}

func invalidateRiderHistory(userID string) {
	cache.Delete(
		riderHistoryCacheKey(userID, "active", 10, 0),
		riderHistoryCacheKey(userID, "completed", 10, 0),
		riderHistoryCacheKey(userID, "", 10, 0),
		riderHistoryCacheKey(userID, "active", 20, 0),
		riderHistoryCacheKey(userID, "completed", 20, 0),
	)
}

// offerTimeoutDuration is how long a batch-matched rider has to claim or
// reject a directly-offered order before it falls back to the open marketplace.
const offerTimeoutDuration = 20 * time.Second

// orderBatchWindow is how long freshly-OPEN orders (with no busy-rider
// candidate) are queued before running the Hungarian assignment against
// idle riders, instead of matching each order the instant it arrives — see
// flushBatch.
const orderBatchWindow = 3 * time.Second

type OrderService struct {
	orderRepo    repository.OrderRepo   // interface
	userRepo     repository.UserRepo    // interface
	configRepo   repository.ConfigRepo  // interface
	routeRepo    repository.RouteRepo   // interface
	paymentRepo  repository.PaymentRepo // interface
	earningRepo  repository.EarningRepo // interface
	promoRepo    repository.PromoRepo
	promoService *PromoService
	hub          *ws.Hub
	notifService *NotificationService

	batchMu          sync.Mutex
	pendingBatch     []*batchedOrder
	batchTimerActive bool
}

// batchedOrder is one order waiting out orderBatchWindow, with the idle/busy
// candidates already computed at enqueue time (re-querying at flush time
// isn't worth it — GPS positions don't meaningfully change over ~3s).
type batchedOrder struct {
	order        *domain.Order
	idleRiders   []idleRiderCandidate
	busyEligible []string
}

func NewOrderService(orderRepo repository.OrderRepo, userRepo repository.UserRepo, configRepo repository.ConfigRepo, routeRepo repository.RouteRepo, paymentRepo repository.PaymentRepo, earningRepo repository.EarningRepo, promoRepo repository.PromoRepo, promoService *PromoService, hub *ws.Hub, notifService *NotificationService) *OrderService {
	return &OrderService{
		orderRepo:    orderRepo,
		userRepo:     userRepo,
		configRepo:   configRepo,
		routeRepo:    routeRepo,
		paymentRepo:  paymentRepo,
		earningRepo:  earningRepo,
		promoRepo:    promoRepo,
		promoService: promoService,
		hub:          hub,
		notifService: notifService,
	}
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
		Fragile:       req.Fragile,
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

	distKm := roadDistanceKm(req.PickupLat, req.PickupLng, req.DropLat, req.DropLng)
	baseFare, _ := strconv.ParseFloat(func() string {
		v, _ := s.configRepo.GetConfig(domain.ConfigBaseFareBDT)
		if v == "" {
			return "40"
		}
		return v
	}(), 64)
	perKm, _ := strconv.ParseFloat(func() string {
		v, _ := s.configRepo.GetConfig(domain.ConfigPerKmRateBDT)
		if v == "" {
			return "12"
		}
		return v
	}(), 64)
	fare := math.Round((baseFare+perKm*distKm)*10) / 10
	order.DistanceKm = distKm
	order.Price = fare
	order.FinalPrice = fare

	var promo *domain.PromoCode
	var discount float64
	if req.PromoCode != "" {
		d, p, err := s.promoService.ValidateAndCalculateDiscount(req.PromoCode, custUUID, fare)
		if err != nil {
			return nil, err
		}
		promo = p
		discount = d
		order.PromoID = &promo.ID
		order.DiscountAmount = discount
		order.FinalPrice = fare - discount
	}

	if err := s.orderRepo.CreateOrder(order); err != nil {
		return nil, err
	}

	if promo != nil {
		_ = s.promoRepo.IncrementTotalUses(promo.ID)
		_ = s.promoRepo.RecordUsage(&domain.PromoUsage{
			PromoID:         promo.ID,
			CustomerID:      custUUID,
			OrderID:         order.ID,
			DiscountApplied: discount,
		})
	}

	s.dispatchNewOrder(order)
	invalidateCustomerHistory(customerID)
	return order, nil
}

// etaMinutes returns estimated travel time in whole minutes given a distance in km
// and a speed in km/h. Returns nil when inputs are zero (location unknown).
func etaMinutes(distKm, speedKmh float64) *int {
	if distKm == 0 || speedKmh == 0 {
		return nil
	}
	mins := int(math.Ceil(distKm / speedKmh * 60))
	return &mins
}

// roadDistanceKm returns the actual road distance via OSRM.
// Falls back to haversine if OSRM is unavailable.
func roadDistanceKm(lat1, lng1, lat2, lng2 float64) float64 {
	route, err := osrm.GetRoute(lat1, lng1, lat2, lng2)
	if err != nil {
		return haversineKm(lat1, lng1, lat2, lng2)
	}
	return route.DistanceMeters / 1000
}

// haversineKm returns the great-circle distance between two lat/lng points in km.
func haversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKm = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	return earthRadiusKm * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

type FareEstimate struct {
	DistanceKm      float64     `json:"distance_km"`
	DurationSeconds int         `json:"duration_seconds"`
	BaseFare        int         `json:"base_fare"`
	PerKmRate       int         `json:"per_km_rate"`
	TotalFare       int         `json:"total_fare"`
	DiscountAmount  int         `json:"discount_amount"`
	FinalFare       int         `json:"final_fare"`
	PromoCode       string      `json:"promo_code,omitempty"`
	Coordinates     [][]float64 `json:"coordinates"` // [lng, lat] pairs
}

func (s *OrderService) EstimateFare(pickupLat, pickupLng, dropLat, dropLng float64, promoCode string, customerID string) (*FareEstimate, error) {
	route, err := osrm.GetRoute(pickupLat, pickupLng, dropLat, dropLng)
	if err != nil {
		return nil, fmt.Errorf("route unavailable: %w", err)
	}
	distKm := route.DistanceMeters / 1000
	baseFare, _ := strconv.ParseFloat(func() string {
		v, _ := s.configRepo.GetConfig(domain.ConfigBaseFareBDT)
		if v == "" {
			return "40"
		}
		return v
	}(), 64)
	perKm, _ := strconv.ParseFloat(func() string {
		v, _ := s.configRepo.GetConfig(domain.ConfigPerKmRateBDT)
		if v == "" {
			return "12"
		}
		return v
	}(), 64)
	total := int(math.Round(baseFare + perKm*distKm))

	var discount int
	finalFare := total
	var appliedPromo string

	if promoCode != "" && customerID != "" {
		if custUUID, err := uuid.Parse(customerID); err == nil {
			d, _, promoErr := s.promoService.ValidateAndCalculateDiscount(promoCode, custUUID, float64(total))
			if promoErr == nil {
				discount = int(math.Round(d))
				finalFare = total - discount
				appliedPromo = promoCode
			} else {
				return nil, promoErr
			}
		}
	}

	return &FareEstimate{
		DistanceKm:      math.Round(distKm*100) / 100,
		DurationSeconds: int(math.Round(route.DurationSecs)),
		BaseFare:        int(baseFare),
		PerKmRate:       int(perKm),
		TotalFare:       total,
		DiscountAmount:  discount,
		FinalFare:       finalFare,
		PromoCode:       appliedPromo,
		Coordinates:     route.Coordinates,
	}, nil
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

	// ── 2. Route & destination proximity checks (when rider has active orders) ──
	if _, err := s.checkRouteProximity(rider, order); err != nil {
		return err
	}

	// ClaimOrderAtomic re-checks the active-order count itself, inside the same
	// transaction/advisory-lock as the claim, so the limit can't be bypassed by
	// firing concurrent claim requests (the check above is just an early exit).
	if err := s.orderRepo.ClaimOrderAtomic(orderID, rider.ID, maxOrders); err != nil {
		if errors.Is(err, repository.ErrMaxConcurrentOrders) {
			return fmt.Errorf("you cannot hold more than %d active orders at a time", maxOrders)
		}
		return err
	}

	// Claimed — any outstanding directed batch offer for this order is moot now.
	// Unconditional delete (not gated by who held it): the order might have
	// been claimed by someone other than whoever it was directly offered to
	// (e.g. grabbed via marketplace broadcast a moment before the offer
	// technically expired) — either way, no offer should linger on it.
	if err := sharedredis.Client.Del(context.Background(), offerKeyPrefix+orderID).Err(); err != nil {
		fmt.Printf("[WARN] ClaimOrder: failed to clear offer key for %s: %v\n", orderID, err)
	}

	// Stamp assigned_at so the cancel window can be enforced.
	now := time.Now()
	_ = s.orderRepo.SetAssignedAt(orderID, now)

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
	s.notifService.Send(order.CustomerID.String(), NotifTypeOrder, "Rider Found!", "Your order has been claimed by a rider.",
		map[string]string{"type": "ORDER_CLAIMED", "order_id": orderID})

	// ── Auto-create / append RouteStops ───────────────────────────────
	s.upsertRouteStops(rider.ID, order)

	s.broadcastOrderClaimed(orderID)
	invalidateCustomerHistory(order.CustomerID.String())
	invalidateRiderHistory(riderUserID)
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
	s.notifService.Send(order.CustomerID.String(), NotifTypeOrder, "Order Picked Up", "Your rider has picked up your parcel and is on the way.",
		map[string]string{"type": "ORDER_PICKED_UP", "order_id": orderID})
	invalidateCustomerHistory(order.CustomerID.String())
	invalidateRiderHistory(riderUserID)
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

	if order.PaymentMethod == "SSLCOMMERZ" && order.PaymentStatus != "paid" {
		return errors.New("Customer has not completed payment yet! Please tell the customer to pay from their app before OTP can be generated.")
	}

	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}
	claim, err := s.orderRepo.GetOrderClaimByRiderAndOrder(riderUUID, order.ID)
	if err != nil || claim == nil {
		return errors.New("you are not the assigned rider for this order")
	}

	// customerPhone, err := s.getCustomerPhone(order)
	// if err != nil {
	// 	return fmt.Errorf("could not retrieve customer phone: %w", err)
	// }

	code, err := otp.Generate("delivery:" + orderID)
	if err != nil {
		return fmt.Errorf("failed to generate delivery OTP: %w", err)
	}

	fmt.Printf("\n======================================================\n")
	fmt.Printf("[DELIVERY OTP CODE] Order ID: %s | OTP: %s\n", orderID, code)
	fmt.Printf("======================================================\n\n")

	// SMS sending disabled as per request, OTP shown in app only
	// message := fmt.Sprintf(
	// 	"[Instant Delivery] Your delivery OTP is: %s\nShare this code with your rider to confirm order. Valid for 10 minutes.",
	// 	code,
	// )
	// if err := sms.Send(customerPhone, message); err != nil {
	// 	fmt.Printf("[WARN] OTP generated for order %s but SMS failed: %v\n", orderID, err)
	// }

	// Send real-time notification to customer with the generated OTP code
	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "DELIVERY_OTP_GENERATED",
		Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s","otp":"%s"}`, orderID, code)),
	})
	s.notifService.Send(order.CustomerID.String(), NotifTypeOrder, "Rider Has Arrived", "Your rider is at the drop location. Check your app for the delivery OTP.",
		map[string]string{"type": "DELIVERY_OTP_GENERATED", "order_id": orderID})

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

	if order.PaymentMethod == "SSLCOMMERZ" && order.PaymentStatus != "paid" {
		return errors.New("Customer has not completed payment yet! Please tell the customer to pay from their app before OTP can be generated.")
	}

	if order.PaymentMethod == "SSLCOMMERZ" && order.PaymentStatus != "paid" {
		return errors.New("Customer has not completed payment yet!")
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

	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return errors.New("rider profile not found")
	}

	// Atomically increment total_deliveries — avoids read-modify-write race when
	// a rider completes multiple deliveries concurrently (batch orders).
	if err := s.orderRepo.AtomicIncrDeliveries(rider.ID); err != nil {
		fmt.Printf("[ERROR] VerifyDeliveryOTP: failed to increment deliveries for rider %s: %v\n", rider.ID, err)
	}

	// Non-counter fields (BecameIdleAt, route cleanup) still use a full load+save
	// because they're conditional, low-frequency, and don't share write contention.
	if err := s.routeRepo.MarkStopArrivedByOrder(order.ID, "DROP"); err != nil {
		fmt.Printf("[WARN] VerifyDeliveryOTP: MarkStopArrivedByOrder error: %v\n", err)
	}
	if remaining, cErr := s.orderRepo.GetActiveOrderCount(rider.ID); cErr == nil && remaining == 0 {
		rider.BecameIdleAt = time.Now().UTC()
		if route, rErr := s.routeRepo.GetActiveRoute(rider.ID); rErr == nil && route != nil {
			if err := s.routeRepo.CompleteRoute(route.ID); err != nil {
				fmt.Printf("[WARN] VerifyDeliveryOTP: CompleteRoute error: %v\n", err)
			}
		}
		_ = s.orderRepo.UpdateRider(rider)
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
	s.notifService.Send(order.CustomerID.String(), NotifTypeOrder, "Order Delivered!", "Your parcel has been delivered successfully.",
		map[string]string{"type": "ORDER_DELIVERED", "order_id": orderID})
	// Record payment and credit rider earnings on delivery.
	if order.PaymentMethod == "COD" {
		now := time.Now().UTC()
		if err := s.paymentRepo.Create(&domain.Payment{
			OrderID: order.ID,
			Method:  "COD",
			Amount:  order.FinalPrice,
			Status:  "COLLECTED",
			PaidAt:  &now,
		}); err != nil {
			fmt.Printf("[ERROR] VerifyDeliveryOTP: failed to create COD payment record for order %s: %v\n", orderID, err)
		}
	}
	// Credit rider wallet (both COD and digital — digital also calls this via HandleIPN,
	// but ExistsByOrderID guard makes it idempotent).
	if rider != nil {
		s.creditRiderEarning(order, rider.ID)
		cache.Delete(
			"order:rider:"+rider.ID.String(),
			"rider:profile:"+rider.UserID.String(),
		)
	}

	invalidateCustomerHistory(order.CustomerID.String())
	invalidateRiderHistory(riderUserID)
	return nil
}

// creditRiderEarning creates a RiderEarning record and atomically credits the
// rider's wallet with net earnings after platform fee deduction. Idempotent.
func (s *OrderService) creditRiderEarning(order *domain.Order, riderID uuid.UUID) {
	if exists, err := s.earningRepo.ExistsByOrderID(order.ID); err != nil || exists {
		return
	}

	feeStr, _ := s.configRepo.GetConfig(domain.ConfigPlatformFeePercent)
	feePercent, _ := strconv.ParseFloat(feeStr, 64)
	if feePercent <= 0 || feePercent >= 100 {
		feePercent = 20
	}

	gross := order.FinalPrice
	fee := roundBDT(gross * feePercent / 100)
	net := roundBDT(gross - fee)

	earning := &domain.RiderEarning{
		RiderID:     riderID,
		OrderID:     order.ID,
		BaseAmount:  gross,
		PlatformFee: fee,
		NetEarnings: net,
		Status:      "settled",
	}
	if err := s.earningRepo.Create(earning); err != nil {
		fmt.Printf("[ERROR] creditRiderEarning: failed to create earning for order %s: %v\n", order.ID, err)
		return
	}
	if err := s.orderRepo.AtomicAddWallet(riderID, net); err != nil {
		fmt.Printf("[ERROR] creditRiderEarning: failed to credit wallet for rider %s: %v\n", riderID, err)
	}
}

// roundBDT rounds to 2 decimal places to avoid float drift in money calculations.
func roundBDT(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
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
	Fragile     bool    `json:"fragile"`
	Price       float64 `json:"price"`
}

type orderClaimedPayload struct {
	OrderID string `json:"order_id"`
}

// dispatchNewOrder is the entry point for routing a freshly-OPEN order to
// riders. If a busy rider's existing route is a good fit (batching), the
// order is offered to that one rider first with accept/reject — this is
// already a single-best-fit decision, so it stays instant, no batch window.
// Otherwise the order is queued for orderBatchWindow and matched against
// idle riders via the Hungarian algorithm alongside whatever other orders
// arrive in that same window — see enqueueForBatch/flushBatch.
func (s *OrderService) dispatchNewOrder(order *domain.Order) {
	idleRiders, busyEligible, bestBatch, hasBestBatch := s.routeCandidates(order)
	if hasBestBatch {
		s.offerOrderToRider(order, bestBatch)
		return
	}
	s.enqueueForBatch(order, idleRiders, busyEligible)
}

// idleRiderCandidate is an idle (no active order) online rider, their
// straight-line distance to a candidate order's pickup, and how long they've
// been idle (for the batch-assignment fairness bonus).
type idleRiderCandidate struct {
	userID       string
	distance     float64
	becameIdleAt time.Time
}

// routeCandidates runs a single PostGIS query (OrderRepo.GetOnlineRouteDistances)
// against every rider Postgres knows is online — filtered in SQL via the
// indexed riders.is_online column, never by shipping a Go-side ID list out of
// the in-process WS Hub and back into a query. That keeps this independent of
// how many riders are simultaneously online (1, 100, or 100,000 — same query
// shape either way). It classifies riders into:
//   - idleRiders: riders with no active order, with their distance to pickup
//     (for the expanding-radius broadcast — see broadcastToMarketplace).
//     Riders with no GPS fix yet are dropped entirely; we don't know where
//     they are, so they can't be placed in any radius tier.
//   - busyEligible: busy riders whose current route fits route_proximity_meters
//   - bestBatch: among busyEligible, the one with the smallest added drop
//     distance — the best candidate for a direct batch offer
func (s *OrderService) routeCandidates(order *domain.Order) (idleRiders []idleRiderCandidate, busyEligible []string, bestBatch string, hasBestBatch bool) {
	rows, err := s.orderRepo.GetOnlineRouteDistances(order.PickupLat, order.PickupLng, order.DropLat, order.DropLng)
	if err != nil {
		fmt.Printf("[WARN] routeCandidates: GetOnlineRouteDistances error: %v\n", err)
		return nil, nil, "", false
	}

	maxDist := s.routeProximityMeters()
	bestDist := math.MaxFloat64

	for _, row := range rows {
		if !row.HasActiveRoute {
			if row.HasLocationFix {
				idleRiders = append(idleRiders, idleRiderCandidate{
					userID:       row.UserID,
					distance:     row.PickupDistanceMeters,
					becameIdleAt: row.BecameIdleAt,
				})
			}
			continue
		}
		dist, err := evaluateRouteDistance(row, maxDist)
		if err != nil {
			continue // doesn't fit this busy rider's route — excluded entirely
		}
		busyEligible = append(busyEligible, row.UserID)
		if dist < bestDist {
			bestDist = dist
			bestBatch = row.UserID
			hasBestBatch = true
		}
	}
	return idleRiders, busyEligible, bestBatch, hasBestBatch
}

// enqueueForBatch queues an order (with its idle/busy candidates already
// computed) for orderBatchWindow, starting the flush timer if this is the
// first order to land in an otherwise-empty batch.
func (s *OrderService) enqueueForBatch(order *domain.Order, idleRiders []idleRiderCandidate, busyEligible []string) {
	s.batchMu.Lock()
	s.pendingBatch = append(s.pendingBatch, &batchedOrder{order: order, idleRiders: idleRiders, busyEligible: busyEligible})
	startTimer := !s.batchTimerActive
	if startTimer {
		s.batchTimerActive = true
	}
	s.batchMu.Unlock()

	if startTimer {
		go func() {
			time.Sleep(orderBatchWindow)
			s.flushBatch()
		}()
	}
}

// flushBatch runs once per orderBatchWindow tick. It takes every order
// queued since the last flush and solves the assignment problem (Hungarian
// algorithm) against the union of idle riders seen across all of them, so
// e.g. two orders arriving 1s apart can be paired with the two riders that
// minimize total distance *together*, instead of each grabbing whichever
// rider looked best in isolation (see the README batching section for a
// worked example of why that matters).
//
// Idle-time fairness: each rider's effective cost is discounted by how long
// they've been idle (domain.Rider.BecameIdleAt), so a rider who's been
// waiting longer is more likely to win close calls instead of it being pure
// fastest-tap-wins regardless of wait time.
//
// Orders the algorithm can't pair with any idle rider (more orders than
// riders, or every idle rider too far) fall back to the normal expanding-
// radius marketplace broadcast, same as before this feature existed.
func (s *OrderService) flushBatch() {
	s.batchMu.Lock()
	batch := s.pendingBatch
	s.pendingBatch = nil
	s.batchTimerActive = false
	s.batchMu.Unlock()

	if len(batch) == 0 {
		return
	}

	// Orders can only reach this batch via dispatchNewOrder/DropOrder, before
	// any offer/broadcast has gone out, so they should still be OPEN — but
	// re-check cheaply rather than trust a few-second-old snapshot blindly.
	orders := make([]*batchedOrder, 0, len(batch))
	for _, b := range batch {
		fresh, err := s.orderRepo.GetOrderByID(b.order.ID.String())
		if err != nil || fresh == nil || fresh.Status != "OPEN" {
			continue
		}
		orders = append(orders, b)
	}
	if len(orders) == 0 {
		return
	}

	// Union of every distinct idle rider appearing in any order's candidate list.
	riderIndex := make(map[string]int)
	var riderIDs []string
	var riderBecameIdleAt []time.Time
	for _, b := range orders {
		for _, c := range b.idleRiders {
			if _, ok := riderIndex[c.userID]; !ok {
				riderIndex[c.userID] = len(riderIDs)
				riderIDs = append(riderIDs, c.userID)
				riderBecameIdleAt = append(riderBecameIdleAt, c.becameIdleAt)
			}
		}
	}

	if len(riderIDs) == 0 {
		for _, b := range orders {
			s.broadcastToMarketplace(b.order, b.idleRiders, b.busyEligible)
		}
		return
	}

	const unreachable = 1e9 // matches the sentinel convention in assignment.go
	now := time.Now()
	cost := make([][]float64, len(orders))
	for i, b := range orders {
		row := make([]float64, len(riderIDs))
		for j := range row {
			row[j] = unreachable
		}
		for _, c := range b.idleRiders {
			j := riderIndex[c.userID]
			row[j] = c.distance - idleFairnessBonusMeters(now.Sub(riderBecameIdleAt[j]))
		}
		cost[i] = row
	}

	assignment := hungarianMinCost(cost)

	for i, b := range orders {
		riderIdx := assignment[i]
		if riderIdx < 0 || cost[i][riderIdx] >= unreachable {
			// No viable idle rider for this order in this batch.
			s.broadcastToMarketplace(b.order, b.idleRiders, b.busyEligible)
			continue
		}
		s.offerOrderToRider(b.order, riderIDs[riderIdx])
	}
}

// idleFairnessBonusMeters converts how long a rider has been idle into a
// "discount" on their effective distance for batch assignment, so the same
// fastest-tap rider can't keep winning every order regardless of how long
// others have been waiting. Capped so a long wait can't override a
// genuinely huge distance gap (e.g. 50m/min, capped at 1500m ≈ 30 minutes).
func idleFairnessBonusMeters(idleFor time.Duration) float64 {
	const bonusPerMinute = 50.0
	const maxBonus = 1500.0
	bonus := idleFor.Minutes() * bonusPerMinute
	if bonus > maxBonus {
		return maxBonus
	}
	if bonus < 0 {
		return 0
	}
	return bonus
}

// idleRiderRadiusTiers is the expanding search radius (meters) for idle
// riders: NEW_ORDER reaches riders within tier[0] immediately. If the order
// is still unclaimed after idleRiderRadiusStep, it additionally reaches
// riders within tier[1], and so on — mirrors how real dispatch systems widen
// the search instead of using one fixed radius for every area (a fixed wide
// radius would defeat "instant" delivery; a fixed narrow one would leave
// orders unmatched in lower-density areas).
//
// Capped at 6km — beyond that, a rider is no longer "instant" away (30-45+
// min in city traffic). If no one's within 6km, the existing 15-minute
// order-expiry (StartTimeoutWorker) is the honest answer: tell the customer
// no one's available, rather than force-matching someone too far to be fast.
var idleRiderRadiusTiers = []float64{2000, 4000, 6000}

const idleRiderRadiusStep = 15 * time.Second

// broadcastToMarketplace sends NEW_ORDER to busy-eligible riders immediately
// (already a small, tightly-scoped set via route_proximity_meters) and to
// idle riders within the first radius tier, then widens the idle search
// radius over time via expandIdleRadius until the order is claimed.
func (s *OrderService) broadcastToMarketplace(order *domain.Order, idleRiders []idleRiderCandidate, busyEligible []string) {
	recipients := append([]string{}, busyEligible...)
	recipients = append(recipients, ridersWithinTier(idleRiders, idleRiderRadiusTiers[0])...)
	s.sendNewOrder(order, recipients)

	go s.expandIdleRadius(order, idleRiders, 1)
}

// expandIdleRadius widens the idle-rider search radius one tier at a time,
// stopping once the order is no longer OPEN (claimed/expired/cancelled) or
// the tiers run out.
func (s *OrderService) expandIdleRadius(order *domain.Order, idleRiders []idleRiderCandidate, tierIndex int) {
	if tierIndex >= len(idleRiderRadiusTiers) {
		return
	}
	time.Sleep(idleRiderRadiusStep)

	fresh, err := s.orderRepo.GetOrderByID(order.ID.String())
	if err != nil || fresh == nil || fresh.Status != "OPEN" {
		return // already claimed (or vanished) — no need to widen further
	}

	ring := ridersInRing(idleRiders, idleRiderRadiusTiers[tierIndex-1], idleRiderRadiusTiers[tierIndex])
	if len(ring) > 0 {
		s.sendNewOrder(fresh, ring)
	}

	s.expandIdleRadius(order, idleRiders, tierIndex+1)
}

func ridersWithinTier(idleRiders []idleRiderCandidate, maxDist float64) []string {
	var ids []string
	for _, c := range idleRiders {
		if c.distance <= maxDist {
			ids = append(ids, c.userID)
		}
	}
	return ids
}

func ridersInRing(idleRiders []idleRiderCandidate, minDist, maxDist float64) []string {
	var ids []string
	for _, c := range idleRiders {
		if c.distance > minDist && c.distance <= maxDist {
			ids = append(ids, c.userID)
		}
	}
	return ids
}

type orderOfferPayload struct {
	OrderID          string  `json:"order_id"`
	PickupLat        float64 `json:"pickup_lat"`
	PickupLng        float64 `json:"pickup_lng"`
	DropLat          float64 `json:"drop_lat"`
	DropLng          float64 `json:"drop_lng"`
	ParcelType       string  `json:"parcel_type"`
	Weight           float64 `json:"weight"`
	Description      string  `json:"description"`
	Fragile          bool    `json:"fragile"`
	Price            float64 `json:"price"`
	ExpiresInSeconds int     `json:"expires_in_seconds"`
}

// offerKeyPrefix namespaces directed-offer keys in Redis — shared state
// instead of an in-process map so offer state survives a restart and stays
// consistent across multiple API instances (whichever instance receives the
// claim/reject/timeout for a given order sees the same answer).
const offerKeyPrefix = "order_offer:"

// clearOfferScript atomically deletes the offer key only if it still holds
// riderUserID — needed because reject (rider-initiated) and the timeout
// goroutine (time-initiated) can race to settle the same offer, possibly on
// different API instances.
var clearOfferScript = goredis.NewScript(`
	if redis.call("GET", KEYS[1]) == ARGV[1] then
		return redis.call("DEL", KEYS[1])
	end
	return 0
`)

// clearOfferIfHeldBy removes the offer record for orderID if and only if
// riderUserID is the one currently holding it, reporting whether it did so.
func clearOfferIfHeldBy(orderID, riderUserID string) bool {
	res, err := clearOfferScript.Run(context.Background(), sharedredis.Client, []string{offerKeyPrefix + orderID}, riderUserID).Int()
	if err != nil && err != goredis.Nil {
		fmt.Printf("[WARN] clearOfferIfHeldBy: Redis error: %v\n", err)
		return false
	}
	return res == 1
}

// offerOrderToRider sends a directed ORDER_OFFER to a single rider (instead
// of broadcasting) and schedules a fallback to the open marketplace if they
// neither claim nor reject it within offerTimeoutDuration.
func (s *OrderService) offerOrderToRider(order *domain.Order, riderUserID string) {
	if err := sharedredis.Client.Set(context.Background(), offerKeyPrefix+order.ID.String(), riderUserID, offerTimeoutDuration).Err(); err != nil {
		fmt.Printf("[WARN] offerOrderToRider: Redis error: %v\n", err)
	}

	payload, _ := json.Marshal(orderOfferPayload{
		OrderID:          order.ID.String(),
		PickupLat:        order.PickupLat,
		PickupLng:        order.PickupLng,
		DropLat:          order.DropLat,
		DropLng:          order.DropLng,
		ParcelType:       order.ParcelType,
		Weight:           order.Weight,
		Description:      order.Description,
		Fragile:          order.Fragile,
		Price:            order.FinalPrice,
		ExpiresInSeconds: int(offerTimeoutDuration.Seconds()),
	})
	s.hub.SendToUser(riderUserID, ws.Message{Type: "ORDER_OFFER", Payload: payload})
	s.notifService.Send(riderUserID, NotifTypeOrder, "New Order Offer", fmt.Sprintf("You have %ds to accept a nearby delivery.", int(offerTimeoutDuration.Seconds())),
		map[string]string{"type": "ORDER_OFFER", "order_id": order.ID.String()})

	go func() {
		time.Sleep(offerTimeoutDuration)
		s.settleExpiredOffer(order, riderUserID)
	}()
}

// RejectOrderOffer lets the offered rider decline early so the order reaches
// the open marketplace immediately instead of waiting out the full timeout.
func (s *OrderService) RejectOrderOffer(riderUserID string, orderID string) error {
	if !clearOfferIfHeldBy(orderID, riderUserID) {
		return errors.New("this order is not currently offered to you")
	}

	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}
	if order.Status == "OPEN" {
		s.broadcastNewOrder(order)
	}
	return nil
}

// settleExpiredOffer falls back to the open marketplace if the offered rider
// neither claimed nor explicitly rejected the order within the timeout.
func (s *OrderService) settleExpiredOffer(order *domain.Order, riderUserID string) {
	if !clearOfferIfHeldBy(order.ID.String(), riderUserID) {
		return // already claimed, rejected, or superseded
	}

	fresh, err := s.orderRepo.GetOrderByID(order.ID.String())
	if err != nil || fresh == nil || fresh.Status != "OPEN" {
		return
	}
	s.broadcastNewOrder(fresh)
}

// broadcastNewOrder routes order to the open marketplace: busy riders within
// route_proximity_meters immediately, idle riders via the expanding-radius
// broadcast (see broadcastToMarketplace).
func (s *OrderService) broadcastNewOrder(order *domain.Order) {
	idleRiders, busyEligible, _, _ := s.routeCandidates(order)
	s.broadcastToMarketplace(order, idleRiders, busyEligible)
}

// sendNewOrder pushes NEW_ORDER to exactly the given riders (already
// filtered by routeCandidates) — no further DB lookups.
func (s *OrderService) sendNewOrder(order *domain.Order, riderUserIDs []string) {
	payload, _ := json.Marshal(newOrderPayload{
		OrderID:     order.ID.String(),
		PickupLat:   order.PickupLat,
		PickupLng:   order.PickupLng,
		DropLat:     order.DropLat,
		DropLng:     order.DropLng,
		ParcelType:  order.ParcelType,
		Weight:      order.Weight,
		Description: order.Description,
		Fragile:     order.Fragile,
		Price:       order.FinalPrice,
	})
	msg := ws.Message{Type: "NEW_ORDER", Payload: payload}
	for _, riderUserID := range riderUserIDs {
		s.hub.SendToUser(riderUserID, msg)
		s.notifService.Send(riderUserID, NotifTypeOrder, "New Order Available", "A delivery order is available near you.",
			map[string]string{"type": "NEW_ORDER", "order_id": order.ID.String()})
	}
}

// routeProximityMeters reads the admin-configurable route_proximity_meters
// setting, falling back to a safe default.
func (s *OrderService) routeProximityMeters() float64 {
	proxStr, _ := s.configRepo.GetConfig(domain.ConfigRouteProximityMeters)
	maxDist, _ := strconv.ParseFloat(proxStr, 64)
	if maxDist <= 0 {
		maxDist = 500 // safe default
	}
	return maxDist
}

// evaluateRouteDistance applies the route_proximity_meters threshold to a
// PostGIS-computed RouteDistanceRow, returning the order's drop-to-drop
// distance (used to rank batch candidates) on success. (0, nil) if the rider
// has no active route — not a constraint in that case.
func evaluateRouteDistance(row domain.RouteDistanceRow, maxDist float64) (float64, error) {
	if !row.HasActiveRoute {
		return 0, nil
	}

	// Check 1: New order's pickup → rider's current route line (only when GPS is available)
	// CurrentLat/Lng stay 0,0 until the app sends its first UPDATE_LOCATION ws ping.
	// Skip this check rather than measuring against the Atlantic Ocean (0,0).
	if row.CurrentLat != 0 || row.CurrentLng != 0 {
		if row.PickupToRouteMeters > maxDist {
			return 0, fmt.Errorf(
				"order pickup is %.0fm away from your current route (limit: %.0fm)",
				row.PickupToRouteMeters, maxDist,
			)
		}
	}

	// Check 2: New order's drop → active order's drop destination (always enforced)
	// Ensures the rider is heading to the same general area for all claimed orders.
	if row.DropToDropMeters > maxDist {
		return 0, fmt.Errorf(
			"order destination is %.0fm away from your current delivery destination (limit: %.0fm)",
			row.DropToDropMeters, maxDist,
		)
	}

	return row.DropToDropMeters, nil
}

// checkRouteProximity is the single-rider entry point used at claim time
// (ClaimOrder already knows which one rider to check, so no batch query is
// needed). It runs the same PostGIS distance computation as routeCandidates,
// scoped to one rider, so the rule can never drift between the two paths.
func (s *OrderService) checkRouteProximity(rider *domain.Rider, order *domain.Order) (float64, error) {
	rows, err := s.orderRepo.GetRouteDistances([]string{rider.UserID.String()}, order.PickupLat, order.PickupLng, order.DropLat, order.DropLng)
	if err != nil {
		return 0, fmt.Errorf("could not check active route: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return evaluateRouteDistance(rows[0], s.routeProximityMeters())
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
			if err := s.orderRepo.UpdateRider(rider); err != nil {
				fmt.Printf("[ERROR] RateRider: failed to update rider rating for rider %s: %v\n", claim.RiderID, err)
			}
		}
	}

	invalidateCustomerHistory(customerUserID)
	return nil
}

// GetOrderDetail returns the live status of a single order for the customer who
// placed it — a REST fallback for when the customer's WS connection missed an
// update or the app was restarted mid-delivery.
// GetOrderDetail returns order details for either the customer who placed it
// or the rider currently assigned to it.
func (s *OrderService) GetOrderDetail(requesterID string, orderID string) (*domain.OrderHistoryItemDTO, error) {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, errors.New("order not found")
	}

	// Allow access to the customer OR the assigned rider.
	isCustomer := order.CustomerID.String() == requesterID
	isAssignedRider := false
	if !isCustomer {
		if claim, err := s.orderRepo.GetOrderClaimByOrderID(orderID); err == nil && claim != nil {
			rider, err := s.orderRepo.GetRiderByID(claim.RiderID)
			if err == nil && rider != nil && rider.UserID.String() == requesterID {
				isAssignedRider = true
			}
		}
	}
	if !isCustomer && !isAssignedRider {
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
		Fragile:       order.Fragile,
		PaymentMethod: order.PaymentMethod,
		PickupLat:     order.PickupLat,
		PickupLng:     order.PickupLng,
		DropLat:       order.DropLat,
		DropLng:       order.DropLng,
		AssignedAt:    order.AssignedAt,
		CreatedAt:     order.CreatedAt,
		UpdatedAt:     order.UpdatedAt,
		RiderRating:   order.RiderRating,
		RiderReview:   order.RiderReview,
	}

	if claim, err := s.orderRepo.GetOrderClaimByOrderID(orderID); err == nil && claim != nil {
		if rider, err := s.orderRepo.GetRiderByID(claim.RiderID); err == nil && rider != nil && rider.User != nil {
			if isCustomer {
				// Customer sees rider info
				riderDTO := &domain.OrderRiderDTO{
					ID:           rider.ID.String(),
					Name:         rider.User.Name,
					Phone:        rider.User.Phone,
					ProfilePhoto: rider.User.ProfilePhoto,
					Rating:       rider.Rating,
				}
				if len(rider.Vehicles) > 0 {
					riderDTO.VehicleType = rider.Vehicles[0].Type
					riderDTO.Vehicle = &domain.VehicleProfileDTO{
						Brand:       rider.Vehicles[0].Brand,
						Model:       rider.Vehicles[0].Model,
						PlateNumber: rider.Vehicles[0].PlateNumber,
						Type:        rider.Vehicles[0].Type,
					}
				}
				item.Rider = riderDTO
				if order.Status == "CLAIMED" || order.Status == "PICKED_UP" {
					item.Rider.CurrentLat = rider.CurrentLat
					item.Rider.CurrentLng = rider.CurrentLng

					if rider.CurrentLat != 0 || rider.CurrentLng != 0 {
						speedStr, _ := s.configRepo.GetConfig(domain.ConfigAvgSpeedKmh)
						speed, _ := strconv.ParseFloat(speedStr, 64)
						if speed <= 0 {
							speed = 20
						}
						rLat, rLng := rider.CurrentLat, rider.CurrentLng
						if order.Status == "CLAIMED" {
							toPickup := haversineKm(rLat, rLng, order.PickupLat, order.PickupLng)
							toDropFromPickup := haversineKm(order.PickupLat, order.PickupLng, order.DropLat, order.DropLng)
							item.ETAPickupMinutes = etaMinutes(toPickup, speed)
							item.ETADeliveryMinutes = etaMinutes(toPickup+toDropFromPickup, speed)
						} else {
							toDrop := haversineKm(rLat, rLng, order.DropLat, order.DropLng)
							item.ETADeliveryMinutes = etaMinutes(toDrop, speed)
						}
					}
				}
			} else {
				// Rider sees customer info
				if order.Customer != nil {
					item.Customer = &domain.OrderCustomerDTO{
						ID:           order.Customer.ID.String(),
						Name:         order.Customer.Name,
						Phone:        order.Customer.Phone,
						ProfilePhoto: order.Customer.ProfilePhoto,
					}
				}
			}
		}
	}

	// For customer polling: include delivery OTP from Redis if the order
	// is in PICKED_UP state (OTP was generated by the rider). This acts as
	// a REST fallback when the customer's WebSocket missed the
	// DELIVERY_OTP_GENERATED event (e.g. app was backgrounded or restarted).
	if isCustomer && order.Status == "PICKED_UP" {
		otpKey := "delivery:" + orderID
		if code, err := otp.Peek(otpKey); err == nil && code != "" {
			item.DeliveryOtp = code
		}
	}

	return item, nil
}

// GetRiderLocation is a lightweight, frequently-pollable fallback to the WS
// RIDER_LOCATION_UPDATE feed — returns just lat/lng instead of the full order
// payload, via one no-preload query (OrderRepo.GetActiveRiderLocation), so
// it's safe to call on every poll tick at scale.
func (s *OrderService) GetRiderLocation(customerUserID string, orderID string) (*domain.RiderLocationDTO, error) {
	custUUID, err := uuid.Parse(customerUserID)
	if err != nil {
		return nil, errors.New("invalid customer ID")
	}

	lat, lng, lastActiveAt, found, err := s.orderRepo.GetActiveRiderLocation(custUUID, orderID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("order not found, not active, or has no rider assigned yet")
	}

	return &domain.RiderLocationDTO{
		Lat:          lat,
		Lng:          lng,
		LastActiveAt: lastActiveAt,
	}, nil
}

func (s *OrderService) GetCustomerOrderHistory(customerUserID string, statusFilter string, limit, offset int) ([]domain.OrderHistoryItemDTO, int64, error) {
	type cached struct {
		Items []domain.OrderHistoryItemDTO
		Total int64
	}
	ckey := customerHistoryCacheKey(customerUserID, statusFilter, limit, offset)
	if v, ok := cache.Get[cached](ckey); ok {
		return v.Items, v.Total, nil
	}

	custUUID, err := uuid.Parse(customerUserID)
	if err != nil {
		return nil, 0, errors.New("invalid customer ID")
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

	total, err := s.orderRepo.CountCustomerOrders(custUUID, statuses)
	if err != nil {
		return nil, 0, err
	}

	orders, err := s.orderRepo.GetCustomerOrderHistory(custUUID, statuses, limit, offset)
	if err != nil {
		return nil, 0, err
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
			riderDTO := &domain.OrderRiderDTO{
				ID:           o.Claim.Rider.ID.String(),
				Name:         o.Claim.Rider.User.Name,
				Phone:        o.Claim.Rider.User.Phone,
				ProfilePhoto: o.Claim.Rider.User.ProfilePhoto,
				Rating:       o.Claim.Rider.Rating,
			}
			if len(o.Claim.Rider.Vehicles) > 0 {
				riderDTO.VehicleType = o.Claim.Rider.Vehicles[0].Type
			}
			item.Rider = riderDTO
			if o.Status == "CLAIMED" || o.Status == "PICKED_UP" {
				item.Rider.CurrentLat = o.Claim.Rider.CurrentLat
				item.Rider.CurrentLng = o.Claim.Rider.CurrentLng
			}
		}

		dtoList = append(dtoList, item)
	}

	cache.Set(ckey, cached{Items: dtoList, Total: total}, orderHistoryCacheTTL)
	return dtoList, total, nil
}

func (s *OrderService) GetRiderOrderHistory(riderUserID string, statusFilter string, limit, offset int) ([]domain.OrderHistoryItemDTO, int64, error) {
	type cached struct {
		Items []domain.OrderHistoryItemDTO
		Total int64
	}
	ckey := riderHistoryCacheKey(riderUserID, statusFilter, limit, offset)
	if v, ok := cache.Get[cached](ckey); ok {
		return v.Items, v.Total, nil
	}

	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return nil, 0, errors.New("invalid rider ID")
	}

	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return nil, 0, errors.New("rider profile not found")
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

	total, err := s.orderRepo.CountRiderOrders(rider.ID, statuses)
	if err != nil {
		return nil, 0, err
	}

	orders, err := s.orderRepo.GetRiderOrderHistory(rider.ID, statuses, limit, offset)
	if err != nil {
		return nil, 0, err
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
			item.Customer = &domain.OrderCustomerDTO{
				ID:           o.Customer.ID.String(),
				Name:         o.Customer.Name,
				Phone:        o.Customer.Phone,
				ProfilePhoto: o.Customer.ProfilePhoto,
			}
		}

		dtoList = append(dtoList, item)
	}

	cache.Set(ckey, cached{Items: dtoList, Total: total}, orderHistoryCacheTTL)
	return dtoList, total, nil
}

// ─── Rider Earnings ──────────────────────────────────────────────────────────

// GetRiderEarnings returns a paginated list of earning records for the authenticated rider.
func (s *OrderService) GetRiderEarnings(riderUserID string, limit, offset int) ([]domain.RiderEarning, int64, error) {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return nil, 0, errors.New("invalid rider ID")
	}
	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return nil, 0, errors.New("rider profile not found")
	}
	return s.earningRepo.GetByRiderID(rider.ID, limit, offset)
}

// GetRiderEarningsSummary returns lifetime totals for the authenticated rider.
func (s *OrderService) GetRiderEarningsSummary(riderUserID string) (map[string]interface{}, error) {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return nil, errors.New("invalid rider ID")
	}
	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return nil, errors.New("rider profile not found")
	}
	gross, fee, net, err := s.earningRepo.SumByRiderID(rider.ID)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"total_gross_bdt":    gross,
		"total_platform_fee": fee,
		"total_net_bdt":      net,
		"wallet_balance":     rider.WalletBalance,
		"total_deliveries":   rider.TotalDeliveries,
	}, nil
}

// ─── Order Lifecycle: Cancel & Drop ──────────────────────────────────────────

// CancelOrder allows a customer to cancel their own OPEN or CLAIMED order.
// Returns the cancellation fee charged (0 if no fee). Fee is logged but not
// deducted from a wallet yet — wire to payment when wallet is added.
func (s *OrderService) CancelOrder(customerID string, orderID string) (cancelFee float64, err error) {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return 0, errors.New("order not found")
	}
	if order.CustomerID.String() != customerID {
		return 0, errors.New("you can only cancel your own orders")
	}
	allowedStatuses := map[string]bool{"OPEN": true, "CLAIMED": true}
	if !allowedStatuses[order.Status] {
		return 0, fmt.Errorf("order is in '%s' state and cannot be cancelled", order.Status)
	}

	// CLAIMED orders: enforce cancel window + charge fee + check abuse limit.
	if order.Status == "CLAIMED" && order.AssignedAt != nil {
		windowStr, _ := s.configRepo.GetConfig(domain.ConfigCancelWindowMinutes)
		windowMins, _ := strconv.Atoi(windowStr)
		if windowMins <= 0 {
			windowMins = 2
		}
		elapsed := time.Since(*order.AssignedAt)
		if elapsed > time.Duration(windowMins)*time.Minute {
			return 0, fmt.Errorf("cancel window has passed — you cannot cancel more than %d minute(s) after a rider is assigned", windowMins)
		}

		// Check weekly cancel abuse limit.
		maxStr, _ := s.configRepo.GetConfig(domain.ConfigMaxCancelsPerWeek)
		maxCancels, _ := strconv.Atoi(maxStr)
		if maxCancels <= 0 {
			maxCancels = 3
		}
		since := time.Now().AddDate(0, 0, -7)
		recentCount, _ := s.orderRepo.CountCustomerCancellations(customerID, since)
		if recentCount >= int64(maxCancels) {
			return 0, fmt.Errorf("your ordering is temporarily restricted due to %d cancellations in the last 7 days", recentCount)
		}

		// Resolve cancel fee.
		feeStr, _ := s.configRepo.GetConfig(domain.ConfigCancelFeeBDT)
		cancelFee, _ = strconv.ParseFloat(feeStr, 64)
	}

	// Release the rider's claim slot.
	var riderUserID string
	if order.Status == "CLAIMED" {
		claim, _ := s.orderRepo.GetOrderClaimByOrderID(orderID)
		if claim != nil {
			if err := s.orderRepo.CancelClaimAndReopenOrder(orderID, claim.RiderID); err != nil {
				fmt.Printf("[ERROR] CancelOrder: failed to release claim for order %s rider %s: %v\n", orderID, claim.RiderID, err)
			}
			riderUserID = claim.RiderID.String()
		}
	}

	if err := s.orderRepo.UpdateOrderStatus(orderID, "CANCELLED"); err != nil {
		return 0, err
	}

	custUUID, _ := uuid.Parse(customerID)

	// Log the fee as a distinct event so CountCustomerCancellations can find it.
	if cancelFee > 0 {
		feeNote := fmt.Sprintf("Customer cancelled after rider assigned. Cancellation fee: %.0f BDT.", cancelFee)
		_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
			OrderID:   order.ID,
			EventType: "RIDER_CANCEL_FEE",
			ActorID:   &custUUID,
			ActorType: "customer",
			Note:      feeNote,
		})
		// Notify rider of compensation.
		if riderUserID != "" {
			compMsg := fmt.Sprintf("Order cancelled by customer. You will receive %.0f BDT compensation.", cancelFee)
			s.notifService.Send(riderUserID, NotifTypeOrder, "Order Cancelled — Compensation", compMsg, map[string]string{"order_id": orderID})
		}
	} else if riderUserID != "" {
		// Cancelled within window but no fee (e.g., fee=0 config) — still notify rider.
		s.notifService.Send(riderUserID, NotifTypeOrder, "Order Cancelled", "The customer cancelled the order.", map[string]string{"order_id": orderID})
	}

	// Notify rider via WebSocket regardless.
	if riderUserID != "" {
		payload, _ := json.Marshal(map[string]string{"order_id": orderID})
		s.hub.SendToUser(riderUserID, ws.Message{Type: "ORDER_CANCELLED", Payload: payload})
	}

	_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
		OrderID:   order.ID,
		EventType: "CANCELLED",
		ActorID:   &custUUID,
		ActorType: "customer",
		Note:      "Customer cancelled the order.",
	})

	s.broadcastOrderCancelled(orderID)
	invalidateCustomerHistory(customerID)
	if riderUserID != "" {
		invalidateRiderHistory(riderUserID)
	}
	return cancelFee, nil
}

// DropOrder allows a rider to unclaim a CLAIMED order, returning it to OPEN
// so another rider can pick it up.
func (s *OrderService) DropOrder(riderUserID string, orderID string) error {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return errors.New("invalid rider ID")
	}

	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return errors.New("rider profile not found")
	}

	// Verify rider owns the claim
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return errors.New("order not found")
	}
	if order.Status != "CLAIMED" {
		return fmt.Errorf("order is in '%s' state; only CLAIMED orders can be dropped", order.Status)
	}

	claim, err := s.orderRepo.GetOrderClaimByRiderAndOrder(riderUUID, order.ID)
	if err != nil || claim == nil {
		return errors.New("you are not the assigned rider for this order")
	}

	// Atomically remove claim and revert order to OPEN
	if err := s.orderRepo.CancelClaimAndReopenOrder(orderID, rider.ID); err != nil {
		return err
	}

	// Clean up route stops for this order
	orderUUID, _ := uuid.Parse(orderID)
	_ = s.routeRepo.DeleteStopsByOrder(orderUUID)

	_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
		OrderID:   order.ID,
		EventType: "DROPPED",
		ActorID:   &riderUUID,
		ActorType: "rider",
		Note:      "Rider dropped the order back to the marketplace.",
	})

	// Notify customer that rider dropped the order
	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "ORDER_DROPPED_BY_RIDER",
		Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s"}`, orderID)),
	})
	s.notifService.Send(order.CustomerID.String(), NotifTypeOrder, "Rider Dropped Order", "Your order is being reassigned to another rider.",
		map[string]string{"type": "ORDER_DROPPED", "order_id": orderID})

	// Re-dispatch the order so it can be batch-offered or re-broadcast
	s.dispatchNewOrder(order)
	invalidateCustomerHistory(order.CustomerID.String())
	invalidateRiderHistory(riderUserID)
	return nil
}

// GetOrderEvents returns the full lifecycle event log for an order.
// Both the customer who placed the order and any rider involved can view it.
func (s *OrderService) GetOrderEvents(requesterID string, orderID string) ([]domain.OrderEvent, error) {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return nil, errors.New("order not found")
	}

	// Allow customer who owns the order or the assigned rider
	isOwner := order.CustomerID.String() == requesterID
	isRider := false
	if !isOwner {
		// Check if requester is the rider assigned to this order
		riderUUID, parseErr := uuid.Parse(requesterID)
		if parseErr == nil {
			rider, _ := s.orderRepo.GetRiderByUserID(riderUUID)
			if rider != nil {
				claim, _ := s.orderRepo.GetOrderClaimByOrderID(orderID)
				if claim != nil && claim.RiderID == rider.ID {
					isRider = true
				}
			}
		}
	}

	if !isOwner && !isRider {
		return nil, errors.New("you do not have permission to view events for this order")
	}

	return s.orderRepo.GetOrderEvents(orderID)
}

// GetOrderLocationHistory returns the rider's GPS trail for an order — an
// admin-only dispute/audit tool. Permission is gated by the handler (role ==
// "admin"), so no ownership check is needed here.
func (s *OrderService) GetOrderLocationHistory(orderID string) ([]domain.RiderLocationHistoryPointDTO, error) {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return nil, errors.New("order not found")
	}

	points, err := s.orderRepo.GetOrderLocationHistory(orderID)
	if err != nil {
		return nil, err
	}

	dtoList := make([]domain.RiderLocationHistoryPointDTO, 0, len(points))
	for _, p := range points {
		dtoList = append(dtoList, domain.RiderLocationHistoryPointDTO{
			Lat:       p.Lat,
			Lng:       p.Lng,
			Speed:     p.Speed,
			Heading:   p.Heading,
			CreatedAt: p.CreatedAt,
		})
	}
	return dtoList, nil
}

// ─── Background Workers ───────────────────────────────────────────────────────

// StartTimeoutWorker runs a background goroutine that expires OPEN orders
// which have not been claimed within the configured timeout (default: 15 minutes).
// It ticks every minute and marks expired orders as EXPIRED.
func (s *OrderService) StartTimeoutWorker(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.expireStaleOrders()
			}
		}
	}()
}

const orderTimeoutMinutes = 15

func (s *OrderService) expireStaleOrders() {
	cutoff := time.Now().Add(-orderTimeoutMinutes * time.Minute)
	orders, err := s.orderRepo.GetExpiredOpenOrders(cutoff)
	if err != nil {
		fmt.Printf("[WARN] expireStaleOrders: fetch failed: %v\n", err)
		return
	}

	for _, order := range orders {
		if err := s.orderRepo.UpdateOrderStatus(order.ID.String(), "EXPIRED"); err != nil {
			fmt.Printf("[WARN] expireStaleOrders: could not expire order %s: %v\n", order.ID, err)
			continue
		}
		_ = s.orderRepo.AppendOrderEvent(&domain.OrderEvent{
			OrderID:   order.ID,
			EventType: "EXPIRED",
			ActorType: "system",
			Note:      fmt.Sprintf("Order expired after %d minutes with no rider claim.", orderTimeoutMinutes),
		})
		// Notify the customer
		s.hub.SendToUser(order.CustomerID.String(), ws.Message{
			Type:    "ORDER_EXPIRED",
			Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s"}`, order.ID.String())),
		})
		s.notifService.Send(order.CustomerID.String(), NotifTypeOrder, "Order Expired", "No rider was available nearby. Please try again.",
			map[string]string{"type": "ORDER_EXPIRED", "order_id": order.ID.String()})
		invalidateCustomerHistory(order.CustomerID.String())
		fmt.Printf("[INFO] Order %s expired (no claim in %d min)\n", order.ID, orderTimeoutMinutes)
	}
}

// broadcastOrderCancelled notifies all online riders to remove the order from their feed.
func (s *OrderService) broadcastOrderCancelled(orderID string) {
	payload, _ := json.Marshal(map[string]string{"order_id": orderID})
	s.hub.BroadcastToRiders(ws.Message{Type: "ORDER_CANCELLED", Payload: payload})
}

// GetAvailableOrders returns all OPEN orders near the rider
func (s *OrderService) GetAvailableOrders(riderUserID string) ([]domain.Order, error) {
	riderUUID, err := uuid.Parse(riderUserID)
	if err != nil {
		return nil, errors.New("invalid rider ID")
	}

	rider, err := s.orderRepo.GetRiderByUserID(riderUUID)
	if err != nil || rider == nil {
		return nil, errors.New("rider profile not found")
	}

	maxDistMeters := s.routeProximityMeters()
	return s.orderRepo.GetAvailableOrders(rider.ID, maxDistMeters)
}

// AutoGenerateDeliveryOTP is called by the payment service when an SSL payment succeeds.
// It generates the delivery OTP and sends it to the customer without rider verification,
// because the payment success itself acts as the trigger if the order is already PICKED_UP.
func (s *OrderService) AutoGenerateDeliveryOTP(orderID string) {
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil || order.Status != "PICKED_UP" {
		return
	}
	// customerPhone, err := s.getCustomerPhone(order)
	// if err != nil {
	// 	return
	// }
	code, err := otp.Generate("delivery:" + orderID)
	if err != nil {
		return
	}

	fmt.Printf("\n======================================================\n")
	fmt.Printf("[AUTO DELIVERY OTP CODE] Order ID: %s | OTP: %s\n", orderID, code)
	fmt.Printf("======================================================\n\n")

	// SMS sending disabled as per request, OTP shown in app only
	// message := fmt.Sprintf(
	// 	"[Instant Delivery] Payment Successful! Your delivery OTP is: %s\nShare this code with your rider to confirm order.",
	// 	code,
	// )
	// if err := sms.Send(customerPhone, message); err != nil {
	// 	fmt.Printf("[WARN] Auto OTP generated for order %s but SMS failed: %v\n", orderID, err)
	// }

	// Send real-time notification to customer with the generated OTP code
	s.hub.SendToUser(order.CustomerID.String(), ws.Message{
		Type:    "DELIVERY_OTP_GENERATED",
		Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s","otp":"%s"}`, orderID, code)),
	})

	// Notify the rider that payment was successful so they know they can submit the OTP
	if claim, err := s.orderRepo.GetOrderClaimByOrderID(orderID); err == nil && claim != nil {
		s.hub.SendToUser(claim.RiderID.String(), ws.Message{
			Type:    "PAYMENT_SUCCESS",
			Payload: json.RawMessage(fmt.Sprintf(`{"order_id":"%s"}`, orderID)),
		})
	}
}
