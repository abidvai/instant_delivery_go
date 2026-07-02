package repository

import (
	"instant_delivery_go/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ConfigRepository struct {
	db *gorm.DB
}

func NewConfigRepository(db *gorm.DB) *ConfigRepository {
	return &ConfigRepository{db: db}
}

// GetConfig returns the string value for a given config key.
// Returns empty string if key not found.
func (r *ConfigRepository) GetConfig(key string) (string, error) {
	var cfg domain.SystemConfig
	err := r.db.Where("key = ?", key).First(&cfg).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	return cfg.Value, nil
}

// SetConfig upserts a config key-value pair.
func (r *ConfigRepository) SetConfig(key, value string) error {
	cfg := domain.SystemConfig{Key: key, Value: value}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&cfg).Error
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
