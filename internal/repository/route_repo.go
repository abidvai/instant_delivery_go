package repository

import (
	"errors"
	"time"

	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RouteRepository struct {
	db *gorm.DB
}

func NewRouteRepository(db *gorm.DB) *RouteRepository {
	return &RouteRepository{db: db}
}

// GetActiveRoute returns the rider's ACTIVE route, with all stops preloaded.
// Returns nil if the rider has no active route.
func (r *RouteRepository) GetActiveRoute(riderID uuid.UUID) (*domain.Route, error) {
	var route domain.Route
	err := r.db.
		Preload("Stops").
		Where("rider_id = ? AND status = ?", riderID, "ACTIVE").
		First(&route).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &route, nil
}

// CreateRoute inserts a new Route record.
func (r *RouteRepository) CreateRoute(route *domain.Route) error {
	return r.db.Create(route).Error
}

// AddRouteStops batch-inserts RouteStop records.
func (r *RouteRepository) AddRouteStops(stops []domain.RouteStop) error {
	if len(stops) == 0 {
		return nil
	}
	return r.db.Create(&stops).Error
}

// GetRouteWithStops fetches a Route with all its stops ordered by sequence.
func (r *RouteRepository) GetRouteWithStops(routeID uuid.UUID) (*domain.Route, error) {
	var route domain.Route
	err := r.db.
		Preload("Stops", func(db *gorm.DB) *gorm.DB {
			return db.Order("sequence ASC")
		}).
		Where("id = ?", routeID).
		First(&route).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &route, err
}

// GetNextSequence returns max(sequence) + 1 for the given route.
// Returns 1 if the route has no stops yet.
func (r *RouteRepository) GetNextSequence(routeID uuid.UUID) (int, error) {
	var result struct {
		MaxSeq *int
	}
	err := r.db.Table("route_stops").
		Select("MAX(sequence) as max_seq").
		Where("route_id = ?", routeID).
		Scan(&result).Error
	if err != nil {
		return 1, err
	}
	if result.MaxSeq == nil {
		return 1, nil
	}
	return *result.MaxSeq + 1, nil
}

// ArriveAtStop marks a RouteStop as ARRIVED.
// It verifies the stop belongs to a route owned by riderID to prevent tampering.
func (r *RouteRepository) ArriveAtStop(stopID uuid.UUID, riderID uuid.UUID) error {
	result := r.db.
		Table("route_stops").
		Joins("JOIN routes ON routes.id = route_stops.route_id").
		Where("route_stops.id = ? AND routes.rider_id = ? AND route_stops.status = ?",
			stopID, riderID, "PENDING").
		Updates(map[string]interface{}{
			"status":     "ARRIVED",
			"arrived_at": time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("stop not found, already arrived, or does not belong to your route")
	}
	return nil
}

// MarkStopArrivedByOrder marks the PENDING stop of the given type (PICKUP/DROP)
// for an order as ARRIVED. Used by the OTP-based pickup/delivery flow, which only
// knows the order ID, not the RouteStop's own ID. A no-op (not an error) if the
// route/stop was never created — e.g. upsertRouteStops failed at claim time.
func (r *RouteRepository) MarkStopArrivedByOrder(orderID uuid.UUID, stopType string) error {
	return r.db.
		Table("route_stops").
		Where("order_id = ? AND type = ? AND status = ?", orderID, stopType, "PENDING").
		Updates(map[string]interface{}{
			"status":     "ARRIVED",
			"arrived_at": time.Now(),
		}).Error
}

// CompleteRoute marks a Route as COMPLETED and records the end time.
func (r *RouteRepository) CompleteRoute(routeID uuid.UUID) error {
	return r.db.Model(&domain.Route{}).
		Where("id = ?", routeID).
		Updates(map[string]interface{}{
			"status":   "COMPLETED",
			"ended_at": time.Now(),
		}).Error
}

// DeleteStopsByOrder removes all route stops for a given order.
// Called when a rider drops (unclaims) an order so the stop list stays accurate.
func (r *RouteRepository) DeleteStopsByOrder(orderID uuid.UUID) error {
	return r.db.Where("order_id = ?", orderID).Delete(&domain.RouteStop{}).Error
}

