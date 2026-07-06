package repository

import (
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/pkg/cache"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const configCacheTTL = 5 * time.Minute

func configCacheKey(key string) string {
	return fmt.Sprintf("config:%s", key)
}

type ConfigRepository struct {
	db *gorm.DB
}

func NewConfigRepository(db *gorm.DB) *ConfigRepository {
	return &ConfigRepository{db: db}
}

// GetAllConfigs returns all config key-value pairs as a map.
func (r *ConfigRepository) GetAllConfigs(keys []string) (map[string]string, error) {
	const cacheKey = "configs:all"
	if v, ok := cache.Get[map[string]string](cacheKey); ok {
		return *v, nil
	}
	result := make(map[string]string)
	for _, key := range keys {
		var cfg domain.SystemConfig
		err := r.db.Where("key = ?", key).First(&cfg).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return nil, err
		}
		result[key] = cfg.Value
	}
	cache.Set(cacheKey, result, configCacheTTL)
	return result, nil
}

// GetConfig returns the string value for a given config key.
// Returns empty string if key not found.
func (r *ConfigRepository) GetConfig(key string) (string, error) {
	if v, ok := cache.Get[string](configCacheKey(key)); ok {
		return *v, nil
	}
	var cfg domain.SystemConfig
	err := r.db.Where("key = ?", key).First(&cfg).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	cache.Set(configCacheKey(key), cfg.Value, configCacheTTL)
	return cfg.Value, nil
}

// SetConfig upserts a config key-value pair.
func (r *ConfigRepository) SetConfig(key, value string) error {
	cfg := domain.SystemConfig{Key: key, Value: value}
	err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&cfg).Error
	if err == nil {
		cache.Delete(configCacheKey(key), "configs:all")
	}
	return err
}

// SeedDefaults inserts default config values if they don't already exist.
// Called once on application startup.
func (r *ConfigRepository) SeedDefaults() error {
	defaults := []domain.SystemConfig{
		{Key: domain.ConfigMaxConcurrentOrders, Value: "3"},
		{Key: domain.ConfigRouteProximityMeters, Value: "500"},
		{Key: domain.ConfigCancelWindowMinutes, Value: "2"},
		{Key: domain.ConfigCancelFeeBDT, Value: "20"},
		{Key: domain.ConfigMaxCancelsPerWeek, Value: "3"},
		{Key: domain.ConfigBaseFareBDT, Value: "40"},
		{Key: domain.ConfigPerKmRateBDT, Value: "12"},
		{Key: domain.ConfigAvgSpeedKmh, Value: "20"},
		{Key: domain.ConfigPlatformFeePercent, Value: "20"},
	}
	for _, cfg := range defaults {
		// Only insert if key doesn't exist yet
		var existing domain.SystemConfig
		err := r.db.Where("key = ?", cfg.Key).First(&existing).Error
		if err == gorm.ErrRecordNotFound {
			if err := r.db.Create(&cfg).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
