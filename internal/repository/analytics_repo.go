package repository

import (
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/pkg/cache"

	"gorm.io/gorm"
)

const (
	overviewCacheTTL    = 2 * time.Minute
	timeseriesCacheTTL  = 5 * time.Minute
	topRidersCacheTTL   = 5 * time.Minute
)

type AnalyticsRepository struct {
	db *gorm.DB
}

func NewAnalyticsRepository(db *gorm.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

// OverviewStats is a snapshot of the platform's current state — counts and
// revenue, not a time series (see GetOrdersTimeSeries for that).
type OverviewStats struct {
	TotalCustomers int64 `json:"total_customers"`
	TotalRiders    int64 `json:"total_riders"`
	TotalAdmins    int64 `json:"total_admins"`

	RidersOnlineNow     int64 `json:"riders_online_now"`
	RidersVerified      int64 `json:"riders_verified"`
	RidersPendingVerify int64 `json:"riders_pending_verification"`
	RidersRejected      int64 `json:"riders_rejected"`

	OrdersOpen      int64 `json:"orders_open"`
	OrdersClaimed   int64 `json:"orders_claimed"`
	OrdersPickedUp  int64 `json:"orders_picked_up"`
	OrdersDelivered int64 `json:"orders_delivered"`
	OrdersCancelled int64 `json:"orders_cancelled"`
	OrdersExpired   int64 `json:"orders_expired"`

	TotalRevenue float64 `json:"total_revenue"`
	RevenueToday float64 `json:"revenue_today"`
}

// GetOverview runs a handful of COUNT/SUM queries — fine for an admin-only,
// infrequently-called dashboard endpoint; not worth collapsing into one
// mega-query for a handler that isn't on any hot path.
func (r *AnalyticsRepository) GetOverview() (*OverviewStats, error) {
	const key = "analytics:overview"
	if v, ok := cache.Get[OverviewStats](key); ok {
		return v, nil
	}

	var s OverviewStats

	r.db.Model(&domain.User{}).Where("role = ?", "customer").Count(&s.TotalCustomers)
	r.db.Model(&domain.User{}).Where("role = ?", "rider").Count(&s.TotalRiders)
	r.db.Model(&domain.User{}).Where("role = ?", "admin").Count(&s.TotalAdmins)

	r.db.Model(&domain.Rider{}).Where("is_online = ?", true).Count(&s.RidersOnlineNow)
	r.db.Model(&domain.User{}).Where("role = ? AND verification_status = ?", "rider", "verified").Count(&s.RidersVerified)
	r.db.Model(&domain.User{}).Where("role = ? AND verification_status = ?", "rider", "pending").Count(&s.RidersPendingVerify)
	r.db.Model(&domain.User{}).Where("role = ? AND verification_status = ?", "rider", "rejected").Count(&s.RidersRejected)

	r.db.Model(&domain.Order{}).Where("status = ?", "OPEN").Count(&s.OrdersOpen)
	r.db.Model(&domain.Order{}).Where("status = ?", "CLAIMED").Count(&s.OrdersClaimed)
	r.db.Model(&domain.Order{}).Where("status = ?", "PICKED_UP").Count(&s.OrdersPickedUp)
	r.db.Model(&domain.Order{}).Where("status = ?", "DELIVERED").Count(&s.OrdersDelivered)
	r.db.Model(&domain.Order{}).Where("status = ?", "CANCELLED").Count(&s.OrdersCancelled)
	r.db.Model(&domain.Order{}).Where("status = ?", "EXPIRED").Count(&s.OrdersExpired)

	r.db.Model(&domain.Order{}).Where("status = ?", "DELIVERED").
		Select("COALESCE(SUM(final_price), 0)").Scan(&s.TotalRevenue)
	r.db.Model(&domain.Order{}).Where("status = ? AND updated_at >= CURRENT_DATE", "DELIVERED").
		Select("COALESCE(SUM(final_price), 0)").Scan(&s.RevenueToday)

	cache.Set(key, s, overviewCacheTTL)
	return &s, nil
}

// DailyOrderStats is one day's row in GetOrdersTimeSeries.
type DailyOrderStats struct {
	Date      string  `json:"date" gorm:"column:date"`
	Created   int64   `json:"created" gorm:"column:created"`
	Delivered int64   `json:"delivered" gorm:"column:delivered"`
	Cancelled int64   `json:"cancelled" gorm:"column:cancelled"`
	Expired   int64   `json:"expired" gorm:"column:expired"`
	Revenue   float64 `json:"revenue" gorm:"column:revenue"`
}

// GetOrdersTimeSeries returns one row per day for the last `days` days
// (including today), oldest first. Days with zero activity still appear
// with zero counts — generate_series guarantees no gaps, which matters for
// a clean line chart on the frontend (a missing day reads very differently
// from a zero day).
func (r *AnalyticsRepository) GetOrdersTimeSeries(days int) ([]DailyOrderStats, error) {
	key := fmt.Sprintf("analytics:timeseries:%d", days)
	if v, ok := cache.Get[[]DailyOrderStats](key); ok {
		return *v, nil
	}

	var rows []DailyOrderStats
	err := r.db.Raw(`
		SELECT
			TO_CHAR(d.day, 'YYYY-MM-DD') AS date,
			COALESCE(created.cnt, 0) AS created,
			COALESCE(delivered.cnt, 0) AS delivered,
			COALESCE(cancelled.cnt, 0) AS cancelled,
			COALESCE(expired.cnt, 0) AS expired,
			COALESCE(delivered.revenue, 0) AS revenue
		FROM generate_series(
			CURRENT_DATE - (? - 1) * INTERVAL '1 day', CURRENT_DATE, INTERVAL '1 day'
		) AS d(day)
		LEFT JOIN (
			SELECT DATE(created_at) AS day, COUNT(*) AS cnt
			FROM orders GROUP BY DATE(created_at)
		) created ON created.day = d.day
		LEFT JOIN (
			SELECT DATE(updated_at) AS day, COUNT(*) AS cnt, SUM(final_price) AS revenue
			FROM orders WHERE status = 'DELIVERED' GROUP BY DATE(updated_at)
		) delivered ON delivered.day = d.day
		LEFT JOIN (
			SELECT DATE(updated_at) AS day, COUNT(*) AS cnt
			FROM orders WHERE status = 'CANCELLED' GROUP BY DATE(updated_at)
		) cancelled ON cancelled.day = d.day
		LEFT JOIN (
			SELECT DATE(updated_at) AS day, COUNT(*) AS cnt
			FROM orders WHERE status = 'EXPIRED' GROUP BY DATE(updated_at)
		) expired ON expired.day = d.day
		ORDER BY d.day
	`, days).Scan(&rows).Error
	if err == nil {
		cache.Set(key, rows, timeseriesCacheTTL)
	}
	return rows, err
}

// TopRider is one row in GetTopRiders.
type TopRider struct {
	RiderID         string  `json:"rider_id" gorm:"column:rider_id"`
	Name            string  `json:"name" gorm:"column:name"`
	Phone           string  `json:"phone" gorm:"column:phone"`
	TotalDeliveries int     `json:"total_deliveries" gorm:"column:total_deliveries"`
	Rating          float64 `json:"rating" gorm:"column:rating"`
}

// GetTopRiders returns the highest-volume riders by total completed deliveries.
func (r *AnalyticsRepository) GetTopRiders(limit int) ([]TopRider, error) {
	key := fmt.Sprintf("analytics:top-riders:%d", limit)
	if v, ok := cache.Get[[]TopRider](key); ok {
		return *v, nil
	}

	var rows []TopRider
	err := r.db.Table("riders").
		Joins("JOIN users ON users.id = riders.user_id").
		Select("riders.id AS rider_id, users.name, users.phone, riders.total_deliveries, riders.rating").
		Order("riders.total_deliveries DESC").
		Limit(limit).
		Scan(&rows).Error
	if err == nil {
		cache.Set(key, rows, topRidersCacheTTL)
	}
	return rows, err
}
