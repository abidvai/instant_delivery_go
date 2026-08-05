package repository

import (
	"instant_delivery_go/internal/domain"
	"time"

	"github.com/google/uuid"
)

// UserRepo defines all DB operations related to users.
// Services depend on this interface — not the concrete struct.
// This makes unit testing possible (mock implementations).
type UserRepo interface {
	CreateUser(user *domain.User) error
	GetUserByPhone(phone string) (*domain.User, error)
	GetUserByID(id string) (*domain.User, error)
	GetUserProfile(id string) (*domain.User, error)
	UpdateUser(user *domain.User) error
	ReplaceAddresses(user *domain.User, addresses []domain.Address) error
	ReplaceDocuments(user *domain.User, docs []domain.RiderDocument) error
	CreateRiderDocument(doc *domain.RiderDocument) error
	GetPendingRiders() ([]domain.User, error)
	GetRiderDocument(docID string) (*domain.RiderDocument, error)
	UpdateRiderDocument(doc *domain.RiderDocument) error
	// GetUsersFiltered returns a paginated, filtered user list plus total count.
	GetUsersFiltered(role, status, verificationStatus, search string, limit, offset int) ([]domain.User, int64, error)
	GetUserByGoogleID(googleID string) (*domain.User, error)
	GetUserByEmail(email string) (*domain.User, error)
	GetRiderDocumentsByUserID(userID string) ([]domain.RiderDocument, error)
	GetSMSOptInPhones(batchSize, offset int) ([]string, error)
	GetActiveUserIDs(batchSize, offset int) ([]string, error)
}

// RiderRepo defines all DB operations specific to riders.
type RiderRepo interface {
	CreateRider(rider *domain.Rider) error
	GetRiderByUserID(userID string) (*domain.Rider, error)
	CreateVehicle(vehicle *domain.Vehicle) error
	UpdateRider(rider *domain.Rider) error
	UpdateVehicle(vehicle *domain.Vehicle) error
	HasActiveOrders(riderID uuid.UUID) (bool, error)
	// UpdateLocation updates the rider's current_lat/lng/current_location/last_active_at.
	UpdateLocation(userID string, lat, lng float64) error
	// SetOffline marks a rider offline — called when their WS connection drops.
	SetOffline(userID string) error
	// SetOnlineStatus sets is_online explicitly — called from the rider's manual toggle.
	SetOnlineStatus(userID string, online bool) error
}

// OrderRepo defines all DB operations for orders, claims, and events.
type OrderRepo interface {
	GetAvailableOrders(riderID uuid.UUID, maxDistanceMeters float64) ([]domain.Order, error)
	CreateOrder(order *domain.Order) error
	GetOrderByID(orderID string) (*domain.Order, error)
	UpdateOrderStatus(orderID string, status string) error
	UpdatePaymentStatus(orderID string, paymentStatus string) error
	// ClaimOrderAtomic uses SELECT FOR UPDATE SKIP LOCKED — only one caller wins.
	// The active-order count is checked against maxActiveOrders inside the same
	// transaction (behind a per-rider advisory lock), so it's race-free.
	ClaimOrderAtomic(orderID string, riderID uuid.UUID, maxActiveOrders int) error
	// GetOrderClaimByRiderAndOrder verifies the rider owns the active claim.
	GetOrderClaimByRiderAndOrder(riderUserID uuid.UUID, orderID uuid.UUID) (*domain.OrderClaim, error)
	// GetRiderByUserID fetches the rider profile for a given user UUID.
	GetRiderByUserID(userID uuid.UUID) (*domain.Rider, error)
	AppendOrderEvent(event *domain.OrderEvent) error
	UpdateRider(rider *domain.Rider) error
	// AtomicIncrDeliveries atomically increments total_deliveries by 1 via SQL expression.
	AtomicIncrDeliveries(riderID uuid.UUID) error
	// AtomicAddWallet atomically adds amount to wallet_balance via SQL expression.
	AtomicAddWallet(riderID uuid.UUID, amount float64) error
	GetOrderClaimByOrderID(orderID string) (*domain.OrderClaim, error)
	SaveOrder(order *domain.Order) error
	CalculateRiderAverageRating(riderID uuid.UUID) (float64, error)
	GetRiderByID(riderID uuid.UUID) (*domain.Rider, error)
	// GetActiveRiderLocation is a lightweight, no-preload poll endpoint for the
	// assigned rider's current lat/lng on a single active order.
	GetActiveRiderLocation(customerUserID uuid.UUID, orderID string) (lat, lng float64, lastActiveAt time.Time, found bool, err error)
	GetCustomerOrderHistory(customerID uuid.UUID, statuses []string, limit, offset int) ([]domain.Order, error)
	CountCustomerOrders(customerID uuid.UUID, statuses []string) (int64, error)
	GetRiderOrderHistory(riderID uuid.UUID, statuses []string, limit, offset int) ([]domain.Order, error)
	CountRiderOrders(riderID uuid.UUID, statuses []string) (int64, error)
	// GetActiveOrderCount returns how many CLAIMED/PICKED_UP orders the rider currently has.
	GetActiveOrderCount(riderID uuid.UUID) (int, error)
	// GetOrderEvents returns all lifecycle events for an order, oldest first.
	GetOrderEvents(orderID string) ([]domain.OrderEvent, error)
	// GetOrderLocationHistory returns the rider's GPS trail for an order, oldest first.
	GetOrderLocationHistory(orderID string) ([]domain.RiderLocation, error)
	// AppendRiderLocationHistory logs one GPS trail point for an order.
	AppendRiderLocationHistory(orderID string, riderUserID string, lat, lng, speed, heading float64) error
	// GetOrderCustomerID is a cheap single-column lookup of an order's customer_id.
	GetOrderCustomerID(orderID string) (string, error)
	// CancelClaimAndReopenOrder atomically removes the claim and puts the order back to OPEN.
	CancelClaimAndReopenOrder(orderID string, riderID uuid.UUID) error
	// GetExpiredOpenOrders returns OPEN orders created before the given cutoff time.
	GetExpiredOpenOrders(cutoff time.Time) ([]domain.Order, error)
	// SetAssignedAt stamps the moment a rider claimed the order (for cancel-window enforcement).
	SetAssignedAt(orderID string, t time.Time) error
	// CountCustomerCancellations counts how many times this customer cancelled a
	// CLAIMED order (after rider assigned) within the given time window.
	CountCustomerCancellations(customerID string, since time.Time) (int64, error)

	// GetRouteDistances runs a single PostGIS query to compute, for every rider
	// in userIDs, whether they have an active route and the geodesic distance
	// from that route to the candidate pickup/drop point. Replaces the old
	// per-rider Go-side haversine loop with one DB round-trip.
	GetRouteDistances(userIDs []string, pickupLat, pickupLng, dropLat, dropLng float64) ([]domain.RouteDistanceRow, error)
	// GetOnlineRouteDistances is GetRouteDistances' sibling for the dispatch
	// path: filters by riders.is_online (an indexed DB column) instead of a
	// Go-supplied ID list, so it scales independently of how many riders are
	// online — no list of IDs ever has to round-trip through app memory.
	GetOnlineRouteDistances(pickupLat, pickupLng, dropLat, dropLng float64) ([]domain.RouteDistanceRow, error)
}

// ConfigRepo defines admin-configurable key-value settings.
type ConfigRepo interface {
	GetConfig(key string) (string, error)
	GetAllConfigs(keys []string) (map[string]string, error)
	SetConfig(key, value string) error
	SeedDefaults() error
}

// AnalyticsRepo defines read-only reporting/dashboard queries for admins.
type AnalyticsRepo interface {
	GetOverview() (*OverviewStats, error)
	GetOrdersTimeSeries(days int) ([]DailyOrderStats, error)
	GetTopRiders(limit int) ([]TopRider, error)
}

// AuditLogRepo defines storage for the admin action audit trail.
type AuditLogRepo interface {
	Create(log *domain.AdminAuditLog) error
	GetLogs(adminID, action, targetType, targetID string, limit, offset int) ([]domain.AdminAuditLog, int64, error)
}

// NotificationRepo manages FCM device tokens and notification history.
type NotificationRepo interface {
	UpsertDeviceToken(userID, token, platform string) error
	GetTokensByUserID(userID string) ([]string, error)
	DeleteToken(token string) error
	SaveNotification(n *domain.Notification) error
	GetNotifications(userID string, limit, offset int) ([]domain.Notification, int64, error)
	GetUnreadCount(userID string) (int64, error)
	MarkAsRead(notifID, userID string) error
	MarkAllAsRead(userID string) error
	DeleteNotification(notifID, userID string) error
	DeleteAllNotifications(userID string) error
}

// AddressRepo manages individual address CRUD for users.
type AddressRepo interface {
	GetAddresses(userID string) ([]domain.Address, error)
	CreateAddress(address *domain.Address) error
	GetAddressByID(id, userID string) (*domain.Address, error)
	UpdateAddress(address *domain.Address) error
	DeleteAddress(id, userID string) error
	ClearDefault(userID string) error
	SetDefaultAtomic(addressID, userID string) error
}

// PaymentRepo manages digital payment records.
type PaymentRepo interface {
	Create(p *domain.Payment) error
	GetByOrderID(orderID uuid.UUID) (*domain.Payment, error)
	GetByGatewayTranID(tranID string) (*domain.Payment, error)
	Update(p *domain.Payment) error
}

// EarningRepo manages rider earnings records.
type EarningRepo interface {
	Create(e *domain.RiderEarning) error
	GetByRiderID(riderID uuid.UUID, limit, offset int) ([]domain.RiderEarning, int64, error)
	SumByRiderID(riderID uuid.UUID) (totalGross, totalFee, totalNet float64, err error)
	ExistsByOrderID(orderID uuid.UUID) (bool, error)
}

// RouteRepo defines DB operations for Route and RouteStop lifecycle.
type RouteRepo interface {
	// GetActiveRoute returns the rider's current ACTIVE route (nil if none).
	GetActiveRoute(riderID uuid.UUID) (*domain.Route, error)
	// CreateRoute inserts a new Route record.
	CreateRoute(route *domain.Route) error
	// AddRouteStops appends one or more RouteStop records.
	AddRouteStops(stops []domain.RouteStop) error
	// GetRouteWithStops returns a route with all its stops preloaded.
	GetRouteWithStops(routeID uuid.UUID) (*domain.Route, error)
	// GetNextSequence returns max(sequence)+1 for a route (for appending stops).
	GetNextSequence(routeID uuid.UUID) (int, error)
	// ArriveAtStop marks a stop as ARRIVED and sets ArrivedAt timestamp.
	ArriveAtStop(stopID uuid.UUID, riderID uuid.UUID) error
	// MarkStopArrivedByOrder marks the PENDING stop of the given type (PICKUP/DROP)
	// for an order as ARRIVED — used to keep RouteStops in sync with the OTP-based
	// pickup/delivery flow, which doesn't know the stop's own ID.
	MarkStopArrivedByOrder(orderID uuid.UUID, stopType string) error
	// CompleteRoute marks a route as COMPLETED and sets EndedAt.
	CompleteRoute(routeID uuid.UUID) error
	// DeleteStopsByOrder removes all route stops for a given order (used when rider drops an order).
	DeleteStopsByOrder(orderID uuid.UUID) error
}

// PromoRepo defines DB operations for PromoCodes and PromoUsages.
type PromoRepo interface {
	GetPromoByCode(code string) (*domain.PromoCode, error)
	GetUserUsageCount(promoID, customerID uuid.UUID) (int64, error)
	RecordUsage(usage *domain.PromoUsage) error
	IncrementTotalUses(promoID uuid.UUID) error
	GetActivePromos() ([]domain.PromoCode, error)
	CreatePromo(promo *domain.PromoCode) error
}
