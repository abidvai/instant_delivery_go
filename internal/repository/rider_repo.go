package repository

import (
	"time"

	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RiderRepository struct {
	db *gorm.DB
}

func NewRiderRepository(db *gorm.DB) *RiderRepository {
	return &RiderRepository{db: db}
}

func (r *RiderRepository) CreateRider(rider *domain.Rider) error {
	return r.db.Create(rider).Error
}

func (r *RiderRepository) GetRiderByUserID(userID string) (*domain.Rider, error) {
	var rider domain.Rider
	err := r.db.Preload("User").Preload("Vehicles").Where("user_id = ?", userID).First(&rider).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &rider, nil
}

func (r *RiderRepository) CreateVehicle(vehicle *domain.Vehicle) error {
	return r.db.Create(vehicle).Error
}

func (r *RiderRepository) UpdateRider(rider *domain.Rider) error {
	return r.db.Save(rider).Error
}

func (r *RiderRepository) UpdateVehicle(vehicle *domain.Vehicle) error {
	return r.db.Save(vehicle).Error
}

func (r *RiderRepository) HasActiveOrders(riderID uuid.UUID) (bool, error) {
	count, err := countActiveOrders(r.db, riderID)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// UpdateLocation updates a rider's current position — both the plain
// lat/lng columns and the PostGIS current_location geometry (the latter via
// raw SQL since it's marked read-only `->` on the model: GORM's map Updates
// would otherwise silently drop it).
func (r *RiderRepository) UpdateLocation(userID string, lat, lng float64) error {
	if err := r.db.Model(&domain.Rider{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
		"current_lat":    lat,
		"current_lng":    lng,
		"last_active_at": time.Now().UTC(),
	}).Error; err != nil {
		return err
	}
	return r.db.Exec(
		"UPDATE riders SET current_location = ST_SetSRID(ST_MakePoint(?, ?), 4326) WHERE user_id = ?",
		lng, lat, userID,
	).Error
}

// SetOffline marks a rider offline — called when their WS connection drops
// (cleanly or otherwise), so a crashed app / lost signal doesn't leave
// is_online=true in Postgres pointing at a rider who can't actually receive
// anything. Does not require an active Rider row — a no-op if none exists.
func (r *RiderRepository) SetOffline(userID string) error {
	return r.db.Model(&domain.Rider{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
		"is_online": false,
		"status":    "offline",
	}).Error
}

func (r *RiderRepository) SetOnlineStatus(userID string, online bool) error {
	status := "offline"
	if online {
		status = "online"
	}
	return r.db.Model(&domain.Rider{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
		"is_online": online,
		"status":    status,
	}).Error
}
