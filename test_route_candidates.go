//go:build ignore

package main
import (
	"fmt"
	"log"
	"os"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"instant_delivery_go/internal/domain"
)
func main() {
	_ = godotenv.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgresql://neondb_owner:npg_SV4bUYarKu9l@ep-bitter-block-aovjddrp-pooler.c-2.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil { log.Fatal(err) }

	var rows []domain.RouteDistanceRow
	dropLng, dropLat, pickupLng, pickupLat := 90.415, 23.795, 90.4131, 23.7931
	err = db.Raw(`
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
			WHERE oc.rider_id = r.id AND oc.status IN ('CLAIMED', 'PICKED_UP')
			LIMIT 1
		) active ON true
		WHERE r.is_online = true
	`,
		dropLng, dropLat, // drop_to_drop
		pickupLng, pickupLat, // pickup_to_route
		pickupLng, pickupLat, // pickup_distance
	).Scan(&rows).Error
	if err != nil { log.Fatal(err) }

	fmt.Printf("Found %d online riders\n", len(rows))
	for _, row := range rows {
		fmt.Printf("Rider: %s, ActiveRoute: %v, HasFix: %v, Dist: %f\n", row.UserID, row.HasActiveRoute, row.HasLocationFix, row.PickupDistanceMeters)
	}
}
