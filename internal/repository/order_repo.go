package repository

import (
	"errors"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/pkg/cache"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const orderCacheTTL = 15 * time.Second
const orderClaimCacheTTL = 15 * time.Second
const orderRiderCacheTTL = 30 * time.Second

func orderCacheKey(orderID string) string      { return "order:" + orderID }
func orderClaimCacheKey(orderID string) string { return "order:claim:" + orderID }
func orderRiderCacheKey(riderID string) string { return "order:rider:" + riderID }

type OrderRepository struct {
	db *gorm.DB
}

func NewOrderRepository(db *gorm.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

// CreateOrder inserts a new order into the database.
func (r *OrderRepository) CreateOrder(order *domain.Order) error {
	if err := r.db.Create(order).Error; err != nil {
		return err
	}

	// Populate PostGIS geometry columns for pickup and drop locations.
	// Uses SRID 4326 (WGS84). If PostGIS is not available this will return an error.
	if err := r.db.Exec(
		"UPDATE orders SET pickup_location = ST_SetSRID(ST_MakePoint(pickup_lng, pickup_lat), 4326), drop_location = ST_SetSRID(ST_MakePoint(drop_lng, drop_lat), 4326) WHERE id = ?",
		order.ID,
	).Error; err != nil {
		return err
	}
	return nil
}

// GetOrderByID fetches an order with its customer, pickup address, and drop address preloaded.
func (r *OrderRepository) GetOrderByID(orderID string) (*domain.Order, error) {
	if v, ok := cache.Get[domain.Order](orderCacheKey(orderID)); ok {
		return v, nil
	}
	var order domain.Order
	err := r.db.
		Preload("Customer").
		Preload("PickupAddress").
		Preload("DropAddress").
		Where("id = ?", orderID).
		First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	cache.Set(orderCacheKey(orderID), order, orderCacheTTL)
	return &order, nil
}

// UpdateOrderStatus changes the status of an order.
func (r *OrderRepository) UpdateOrderStatus(orderID string, status string) error {
	result := r.db.Model(&domain.Order{}).
		Where("id = ?", orderID).
		Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("order not found")
	}
	cache.Delete(orderCacheKey(orderID))
	return nil
}

// UpdatePaymentStatus changes the payment status of an order.
func (r *OrderRepository) UpdatePaymentStatus(orderID string, paymentStatus string) error {
	result := r.db.Model(&domain.Order{}).
		Where("id = ?", orderID).
		Update("payment_status", paymentStatus)
	if result.Error != nil {
		return result.Error
	}
	cache.Delete(orderCacheKey(orderID))
	return nil
}

// ErrMaxConcurrentOrders is returned by ClaimOrderAtomic when the rider already
// has maxActiveOrders CLAIMED/PICKED_UP orders.
var ErrMaxConcurrentOrders = errors.New("max concurrent orders reached")

// ClaimOrderAtomic uses a PostgreSQL row-level lock (SELECT FOR UPDATE SKIP LOCKED)
// inside a transaction to ensure only one rider can claim an OPEN order.
// If the order is already taken by another rider, the lock is skipped and an
// "order already taken" error is returned — no deadlocks.
//
// A per-rider advisory lock serializes concurrent ClaimOrder calls from the same
// rider, so the maxActiveOrders check below is race-free even if the rider fires
// two claim requests at once (e.g. from two devices).
func (r *OrderRepository) ClaimOrderAtomic(orderID string, riderID uuid.UUID, maxActiveOrders int) error {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?)::bigint)", riderID.String()).Error; err != nil {
			return err
		}

		activeCount, err := countActiveOrders(tx, riderID)
		if err != nil {
			return err
		}
		if int(activeCount) >= maxActiveOrders {
			return ErrMaxConcurrentOrders
		}

		// 1. Lock the row — SKIP LOCKED means if another tx already locked it,
		//    we immediately see no rows instead of waiting.
		var order domain.Order
		err = tx.Clauses(clause.Locking{
			Strength: "UPDATE",
			Options:  "SKIP LOCKED",
		}).Where("id = ? AND status = ?", orderID, "OPEN").First(&order).Error

		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("order already taken or does not exist")
			}
			return err
		}

		// 2. Update order status to CLAIMED
		if err := tx.Model(&order).Update("status", "CLAIMED").Error; err != nil {
			return err
		}

		// 3. Record the claim
		claim := &domain.OrderClaim{
			OrderID: order.ID,
			RiderID: riderID,
			Status:  "CLAIMED",
		}
		if err := tx.Create(claim).Error; err != nil {
			return err
		}

		return nil
	})
	if err == nil {
		cache.Delete(orderCacheKey(orderID), orderClaimCacheKey(orderID))
	}
	return err
}

// GetOrderClaimByRiderAndOrder verifies that a specific rider owns the active claim.
func (r *OrderRepository) GetOrderClaimByRiderAndOrder(riderUserID uuid.UUID, orderID uuid.UUID) (*domain.OrderClaim, error) {
	// riderUserID here is the user ID of the rider, but order_claims stores the rider profile ID.
	// We join through the riders table to match by user_id.
	var claim domain.OrderClaim
	err := r.db.
		Joins("JOIN riders ON riders.id = order_claims.rider_id").
		Where("riders.user_id = ? AND order_claims.order_id = ? AND order_claims.status = ?",
			riderUserID, orderID, "CLAIMED").
		First(&claim).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &claim, nil
}

// GetRiderByUserID returns the Rider profile for a given user UUID.
func (r *OrderRepository) GetRiderByUserID(userID uuid.UUID) (*domain.Rider, error) {
	var rider domain.Rider
	err := r.db.Preload("User").Preload("Vehicles").Where("user_id = ?", userID).First(&rider).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rider, nil
}

// AppendOrderEvent records a lifecycle event for an order (audit log).
func (r *OrderRepository) AppendOrderEvent(event *domain.OrderEvent) error {
	return r.db.Create(event).Error
}

func (r *OrderRepository) UpdateRider(rider *domain.Rider) error {
	err := r.db.Save(rider).Error
	if err == nil {
		cache.Delete(
			orderRiderCacheKey(rider.ID.String()),
			"rider:profile:"+rider.UserID.String(),
		)
	}
	return err
}

func (r *OrderRepository) AtomicIncrDeliveries(riderID uuid.UUID) error {
	return r.db.Model(&domain.Rider{}).
		Where("id = ?", riderID).
		UpdateColumn("total_deliveries", gorm.Expr("total_deliveries + 1")).Error
}

func (r *OrderRepository) AtomicAddWallet(riderID uuid.UUID, amount float64) error {
	return r.db.Model(&domain.Rider{}).
		Where("id = ?", riderID).
		UpdateColumn("wallet_balance", gorm.Expr("wallet_balance + ?", amount)).Error
}

func (r *OrderRepository) GetOrderClaimByOrderID(orderID string) (*domain.OrderClaim, error) {
	if v, ok := cache.Get[domain.OrderClaim](orderClaimCacheKey(orderID)); ok {
		return v, nil
	}
	var claim domain.OrderClaim
	err := r.db.Where("order_id = ? AND status = ?", orderID, "CLAIMED").First(&claim).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	cache.Set(orderClaimCacheKey(orderID), claim, orderClaimCacheTTL)
	return &claim, nil
}

func (r *OrderRepository) SaveOrder(order *domain.Order) error {
	err := r.db.Save(order).Error
	if err == nil {
		cache.Delete(orderCacheKey(order.ID.String()), orderClaimCacheKey(order.ID.String()))
	}
	return err
}

func (r *OrderRepository) CalculateRiderAverageRating(riderID uuid.UUID) (float64, error) {
	var result struct {
		AvgRating float64
	}
	err := r.db.Table("orders").
		Joins("join order_claims on orders.id = order_claims.order_id").
		Where("order_claims.rider_id = ? AND orders.rider_rating IS NOT NULL", riderID).
		Select("COALESCE(AVG(orders.rider_rating), 5.0) as avg_rating").
		Scan(&result).Error
	if err != nil {
		return 5.0, err
	}
	return result.AvgRating, nil
}

func (r *OrderRepository) GetRiderByID(riderID uuid.UUID) (*domain.Rider, error) {
	if v, ok := cache.Get[domain.Rider](orderRiderCacheKey(riderID.String())); ok {
		return v, nil
	}
	var rider domain.Rider
	err := r.db.Preload("User").Preload("Vehicles").Where("id = ?", riderID).First(&rider).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	cache.Set(orderRiderCacheKey(riderID.String()), rider, orderRiderCacheTTL)
	return &rider, nil
}

// GetActiveRiderLocation returns the assigned rider's current lat/lng for a
// single active (CLAIMED/PICKED_UP) order, scoped to its owning customer, in
// one lightweight no-preload query. Built for a polling fallback to the WS
// RIDER_LOCATION_UPDATE feed at scale — GetOrderByID/GetRiderByID are too
// heavy (3 preloads + a join) to call on every poll tick.
// found=false if the order doesn't belong to this customer, isn't active, or
// has no claim yet.
func (r *OrderRepository) GetActiveRiderLocation(customerUserID uuid.UUID, orderID string) (lat, lng float64, lastActiveAt time.Time, found bool, err error) {
	var result struct {
		CurrentLat   float64
		CurrentLng   float64
		LastActiveAt time.Time
	}
	// Take (not First) — First adds an implicit ORDER BY on the destination
	// struct's first field, which GORM mis-prefixes with the .Table() name
	// here ("orders"."current_lat" doesn't exist; that column is on riders).
	dbErr := r.db.Table("orders").
		Joins("JOIN order_claims ON order_claims.order_id = orders.id AND order_claims.status = 'CLAIMED'").
		Joins("JOIN riders ON riders.id = order_claims.rider_id").
		Where("orders.id = ? AND orders.customer_id = ? AND orders.status IN ('CLAIMED', 'PICKED_UP')", orderID, customerUserID).
		Select("riders.current_lat, riders.current_lng, riders.last_active_at").
		Take(&result).Error

	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return 0, 0, time.Time{}, false, nil
	}
	if dbErr != nil {
		return 0, 0, time.Time{}, false, dbErr
	}
	return result.CurrentLat, result.CurrentLng, result.LastActiveAt, true, nil
}

func (r *OrderRepository) GetCustomerOrderHistory(customerID uuid.UUID, statuses []string, limit, offset int) ([]domain.Order, error) {
	var orders []domain.Order
	query := r.db.Model(&domain.Order{}).
		Where("customer_id = ?", customerID).
		Preload("Claim.Rider.User").
		Order("created_at DESC")

	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}

	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}

	err := query.Find(&orders).Error
	return orders, err
}

func (r *OrderRepository) GetRiderOrderHistory(riderID uuid.UUID, statuses []string, limit, offset int) ([]domain.Order, error) {
	var orders []domain.Order
	query := r.db.Model(&domain.Order{}).
		Where("id IN (SELECT order_id FROM order_claims WHERE rider_id = ?)", riderID).
		Preload("Customer").
		Preload("Claim").
		Order("created_at DESC")

	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}

	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}

	err := query.Find(&orders).Error
	return orders, err
}

func (r *OrderRepository) CountCustomerOrders(customerID uuid.UUID, statuses []string) (int64, error) {
	var count int64
	query := r.db.Model(&domain.Order{}).Where("customer_id = ?", customerID)
	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}
	err := query.Count(&count).Error
	return count, err
}

func (r *OrderRepository) CountRiderOrders(riderID uuid.UUID, statuses []string) (int64, error) {
	var count int64
	query := r.db.Model(&domain.Order{}).
		Where("id IN (SELECT order_id FROM order_claims WHERE rider_id = ?)", riderID)
	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}
	err := query.Count(&count).Error
	return count, err
}

// activeOrderStatuses are the order statuses that count as "in progress" for a rider.
var activeOrderStatuses = []string{"CLAIMED", "PICKED_UP"}

// countActiveOrders returns how many CLAIMED/PICKED_UP orders are linked to riderID
// via order_claims. Shared by GetActiveOrderCount here and RiderRepository.HasActiveOrders
// so the two never drift apart on what "active" means.
func countActiveOrders(db *gorm.DB, riderID uuid.UUID) (int64, error) {
	var count int64
	err := db.Table("orders").
		Joins("JOIN order_claims ON order_claims.order_id = orders.id").
		Where("order_claims.rider_id = ? AND orders.status IN ?", riderID, activeOrderStatuses).
		Count(&count).Error
	return count, err
}

// GetActiveOrderCount returns the number of CLAIMED or PICKED_UP orders the rider has.
func (r *OrderRepository) GetActiveOrderCount(riderID uuid.UUID) (int, error) {
	count, err := countActiveOrders(r.db, riderID)
	return int(count), err
}

// GetRouteDistances computes, in a single PostGIS query, whether each rider
// in userIDs has an active route and the geodesic distance from that route
// to the candidate pickup/drop point — replacing what used to be a Go-side
// haversine loop with one DB round-trip per dispatch event (instead of one
// round-trip per online rider).
//
// For each rider it finds their most pressing active order (PICKED_UP takes
// priority over CLAIMED, same as GetActiveOrderLocation), then computes:
//   - drop_to_drop_meters: distance from that order's drop to the candidate's drop
//   - pickup_to_route_meters: distance from the candidate's pickup to the line
//     segment between the rider's current position and that drop
//
// has_active_route is false when the rider has no CLAIMED/PICKED_UP order, in
// which case both distances are 0 and should be ignored by the caller.
func (r *OrderRepository) GetRouteDistances(userIDs []string, pickupLat, pickupLng, dropLat, dropLng float64) ([]domain.RouteDistanceRow, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var rows []domain.RouteDistanceRow
	err := r.db.Raw(`
		SELECT
			r.user_id::text AS user_id,
			r.current_lat,
			r.current_lng,
			(active.drop_lat IS NOT NULL) AS has_active_route,
			COALESCE(
				ST_Distance(
					ST_SetSRID(ST_MakePoint(active.drop_lng, active.drop_lat), 4326)::geography,
					ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography
				), 0
			) AS drop_to_drop_meters,
			COALESCE(
				ST_Distance(
					ST_MakeLine(
						ST_SetSRID(ST_MakePoint(r.current_lng, r.current_lat), 4326),
						ST_SetSRID(ST_MakePoint(active.drop_lng, active.drop_lat), 4326)
					)::geography,
					ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography
				), 0
			) AS pickup_to_route_meters
		FROM riders r
		LEFT JOIN LATERAL (
			SELECT o.drop_lat, o.drop_lng
			FROM order_claims oc
			JOIN orders o ON o.id = oc.order_id
			WHERE oc.rider_id = r.id AND o.status IN ('CLAIMED', 'PICKED_UP')
			ORDER BY CASE WHEN o.status = 'PICKED_UP' THEN 0 ELSE 1 END, o.created_at DESC
			LIMIT 1
		) active ON true
		WHERE r.user_id::text IN (?)
		  AND (
			-- Idle riders (no active route) are never filtered by distance here —
			-- that's a product rule enforced in Go, not a query optimization.
			active.drop_lat IS NULL
			-- Riders who've never sent a GPS ping have no current_location to
			-- index against; let them through so the Go-side drop-to-drop check
			-- (which doesn't need GPS) still runs.
			OR r.current_location IS NULL
			-- The real filter: GiST-accelerated coarse pre-check so Postgres can
			-- skip far-away busy riders before computing exact line distance.
			-- 50km is intentionally generous — the real threshold
			-- (route_proximity_meters, default 500m) is still enforced in Go.
			OR ST_DWithin(r.current_location, ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography, 50000)
		  )
	`, dropLng, dropLat, pickupLng, pickupLat, userIDs, pickupLng, pickupLat).Scan(&rows).Error
	return rows, err
}

// GetOnlineRouteDistances is GetRouteDistances' sibling for the "find a
// batch candidate among every online rider" path. The difference is the
// filter: instead of taking a Go-supplied list of candidate userIDs (which
// would mean shipping a potentially huge ID list — e.g. tens of thousands at
// scale — out of Postgres into app memory and straight back into the next
// query's IN clause), this filters with "riders.is_online = true" directly,
// an indexed column. Postgres jumps straight to the online subset itself;
// nothing about "who's online" ever has to round-trip through Go.
//
// Same caveat as elsewhere in this codebase: is_online isn't flipped to false
// on an unclean WS disconnect (see README "Sync is_online on disconnect"
// TODO), so this can include a rider whose socket already dropped. Harmless
// here — Hub.SendToUser silently no-ops for anyone not actually connected.
func (r *OrderRepository) GetOnlineRouteDistances(pickupLat, pickupLng, dropLat, dropLng float64) ([]domain.RouteDistanceRow, error) {
	var rows []domain.RouteDistanceRow
	err := r.db.Raw(`
		SELECT
			r.user_id::text AS user_id,
			r.current_lat,
			r.current_lng,
			(active.drop_lat IS NOT NULL) AS has_active_route,
			(r.current_location IS NOT NULL) AS has_location_fix,
			COALESCE(
				ST_Distance(
					ST_SetSRID(ST_MakePoint(active.drop_lng, active.drop_lat), 4326)::geography,
					ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography
				), 0
			) AS drop_to_drop_meters,
			COALESCE(
				ST_Distance(
					ST_MakeLine(
						ST_SetSRID(ST_MakePoint(r.current_lng, r.current_lat), 4326),
						ST_SetSRID(ST_MakePoint(active.drop_lng, active.drop_lat), 4326)
					)::geography,
					ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography
				), 0
			) AS pickup_to_route_meters,
			-- For idle riders (no active route): straight-line distance from their
			-- current position to this order's pickup, used by the expanding-radius
			-- broadcast. Meaningless when has_location_fix is false — Go must check
			-- that flag rather than trusting a COALESCE(...,0) "0m away" here.
			COALESCE(
				ST_Distance(
					r.current_location,
					ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography
				), 0
			) AS pickup_distance_meters,
			r.became_idle_at
		FROM riders r
		LEFT JOIN LATERAL (
			SELECT o.drop_lat, o.drop_lng
			FROM order_claims oc
			JOIN orders o ON o.id = oc.order_id
			WHERE oc.rider_id = r.id AND o.status IN ('CLAIMED', 'PICKED_UP')
			ORDER BY CASE WHEN o.status = 'PICKED_UP' THEN 0 ELSE 1 END, o.created_at DESC
			LIMIT 1
		) active ON true
		WHERE r.is_online = true
		  AND (
			active.drop_lat IS NULL
			OR r.current_location IS NULL
			OR ST_DWithin(r.current_location, ST_SetSRID(ST_MakePoint(?, ?), 4326)::geography, 50000)
		  )
	`, dropLng, dropLat, pickupLng, pickupLat, pickupLng, pickupLat, pickupLng, pickupLat).Scan(&rows).Error
	return rows, err
}

// GetOrderEvents returns all lifecycle events for an order, ordered oldest-first.
func (r *OrderRepository) GetOrderEvents(orderID string) ([]domain.OrderEvent, error) {
	var events []domain.OrderEvent
	err := r.db.Where("order_id = ?", orderID).Order("created_at ASC").Find(&events).Error
	return events, err
}

// GetOrderLocationHistory returns the rider's GPS trail captured during a
// single order's delivery (oldest first) — the admin dispute/audit log.
// Empty if the rider's app never sent UPDATE_LOCATION with this order_id.
func (r *OrderRepository) GetOrderLocationHistory(orderID string) ([]domain.RiderLocation, error) {
	var points []domain.RiderLocation
	err := r.db.Where("order_id = ?", orderID).Order("created_at ASC").Find(&points).Error
	return points, err
}

// AppendRiderLocationHistory logs one GPS trail point for an order, resolving
// the rider's own ID from their userID in the same query. Shared by the WS
// UPDATE_LOCATION handler and the REST PUT /api/rider/location fallback, so
// the two transports can never log this differently.
func (r *OrderRepository) AppendRiderLocationHistory(orderID string, riderUserID string, lat, lng, speed, heading float64) error {
	return r.db.Exec(`
		INSERT INTO rider_locations (id, rider_id, order_id, lat, lng, speed, heading, created_at)
		SELECT gen_random_uuid(), riders.id, ?, ?, ?, ?, ?, ?
		FROM riders WHERE riders.user_id = ?
	`, orderID, lat, lng, speed, heading, time.Now().UTC(), riderUserID).Error
}

// GetOrderCustomerID is a single-column lookup (no preloads) for forwarding
// RIDER_LOCATION_UPDATE to the right customer — cheap enough to call on
// every location ping, unlike GetOrderByID's 3 preloads.
func (r *OrderRepository) GetOrderCustomerID(orderID string) (string, error) {
	var customerID string
	err := r.db.Table("orders").Where("id = ?", orderID).Pluck("customer_id", &customerID).Error
	return customerID, err
}

// CancelClaimAndReopenOrder atomically removes the claim record and reverts the
// order status from CLAIMED back to OPEN so other riders can pick it up.
func (r *OrderRepository) CancelClaimAndReopenOrder(orderID string, riderID uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&domain.Order{}).
			Where("id = ? AND status = 'CLAIMED'", orderID).
			Update("status", "OPEN")
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("order is not in CLAIMED state")
		}
		// Hard-delete the claim so the order appears fresh in the marketplace.
		return tx.Where("order_id = ? AND rider_id = ?", orderID, riderID).
			Delete(&domain.OrderClaim{}).Error
	})
}

// GetExpiredOpenOrders returns all OPEN orders whose created_at is before the cutoff time.
func (r *OrderRepository) GetExpiredOpenOrders(cutoff time.Time) ([]domain.Order, error) {
	var orders []domain.Order
	err := r.db.Where("status = 'OPEN' AND created_at < ?", cutoff).Find(&orders).Error
	return orders, err
}

func (r *OrderRepository) SetAssignedAt(orderID string, t time.Time) error {
	return r.db.Model(&domain.Order{}).Where("id = ?", orderID).Update("assigned_at", t).Error
}

// CountCustomerCancellations counts order events of type RIDER_CANCEL_FEE (customer
// cancelled a claimed order) for this customer since the given time.
func (r *OrderRepository) CountCustomerCancellations(customerID string, since time.Time) (int64, error) {
	var count int64
	err := r.db.Model(&domain.OrderEvent{}).
		Where("actor_id = ? AND actor_type = ? AND event_type = ? AND created_at >= ?",
			customerID, "customer", "RIDER_CANCEL_FEE", since).
		Count(&count).Error
	return count, err
}

func (r *OrderRepository) GetAvailableOrders(riderID uuid.UUID, maxDistanceMeters float64) ([]domain.Order, error) {
	var orders []domain.Order
	err := r.db.Raw(`
		SELECT o.* 
		FROM orders o
		JOIN riders r ON r.id = ?
		WHERE o.status = 'OPEN' 
		  AND r.current_location IS NOT NULL
		  AND ST_Distance(o.pickup_location::geography, r.current_location::geography) <= ?
		ORDER BY o.created_at DESC
		LIMIT 50
	`, riderID, maxDistanceMeters).Scan(&orders).Error
	return orders, err
}
