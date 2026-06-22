package repository

import (
	"errors"
	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
	return r.db.Transaction(func(tx *gorm.DB) error {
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
	return r.db.Save(rider).Error
}

func (r *OrderRepository) GetOrderClaimByOrderID(orderID string) (*domain.OrderClaim, error) {
	var claim domain.OrderClaim
	err := r.db.Where("order_id = ? AND status = ?", orderID, "CLAIMED").First(&claim).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &claim, nil
}

func (r *OrderRepository) SaveOrder(order *domain.Order) error {
	return r.db.Save(order).Error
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
	var rider domain.Rider
	err := r.db.Preload("User").Where("id = ?", riderID).First(&rider).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rider, nil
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

// GetActiveOrderLocation returns the drop lat/lng of the rider's most pressing active order:
// a PICKED_UP order (already collected, en route to drop) takes priority over a merely
// CLAIMED one (not yet picked up), since that's where the rider is actually headed next.
// Ties are broken by most recently claimed. found=false when the rider has no active orders.
func (r *OrderRepository) GetActiveOrderLocation(riderID uuid.UUID) (dropLat, dropLng float64, found bool, err error) {
	var result struct {
		DropLat float64
		DropLng float64
	}
	dbErr := r.db.Table("orders").
		Joins("JOIN order_claims ON order_claims.order_id = orders.id").
		Where("order_claims.rider_id = ? AND orders.status IN ?", riderID, activeOrderStatuses).
		Order("CASE WHEN orders.status = 'PICKED_UP' THEN 0 ELSE 1 END, orders.created_at DESC").
		Select("orders.drop_lat, orders.drop_lng").
		First(&result).Error

	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return 0, 0, false, nil
	}
	if dbErr != nil {
		return 0, 0, false, dbErr
	}
	return result.DropLat, result.DropLng, true, nil
}
