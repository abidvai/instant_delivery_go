package domain

import "time"

// SystemConfig stores admin-configurable key-value settings.
// Keys are strings (e.g. "max_concurrent_orders"), values are stored as strings.
type SystemConfig struct {
	Key       string    `gorm:"primaryKey;type:varchar" json:"key"`
	Value     string    `gorm:"type:text;not null"      json:"value"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"          json:"updated_at"`
}

// Default config keys
const (
	ConfigMaxConcurrentOrders  = "max_concurrent_orders"
	ConfigRouteProximityMeters = "route_proximity_meters"
	ConfigCancelWindowMinutes  = "cancel_window_minutes"
	ConfigCancelFeeBDT         = "cancel_fee_bdt"
	ConfigMaxCancelsPerWeek    = "max_cancels_per_week"
	ConfigBaseFareBDT          = "base_fare_bdt"
	ConfigPerKmRateBDT         = "per_km_rate_bdt"
	ConfigAvgSpeedKmh          = "avg_speed_kmh"          // used for ETA calculation (default 20 km/h city traffic)
	ConfigPlatformFeePercent   = "platform_fee_percent"   // % of order price kept by platform (default 20)
)
