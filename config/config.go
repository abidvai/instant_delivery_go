package config

import (
	"fmt"
	"log"
	"os"

	"instant_delivery_go/internal/domain"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

func ConnectDB() {
	// 1. Load .env file
	err := godotenv.Load()
	if err != nil {
		log.Println("No .env file found, reading from system env variables")
	}
	// 2. Prefer a full DATABASE_URL (useful for hosted DBs like Neon)
	dbURL := os.Getenv("DATABASE_URL")
	var db *gorm.DB
	if dbURL != "" {
		// Neon uses PgBouncer pooling — disable prepared statements to avoid
		// "cached plan must not change result type" errors after schema migrations.
		db, err = gorm.Open(postgres.New(postgres.Config{
			DSN:                  dbURL,
			PreferSimpleProtocol: true,
		}), &gorm.Config{})
	} else {
		// Build DSN from individual env vars for local/dev use
		dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Asia/Dhaka",
			os.Getenv("DB_HOST"),
			os.Getenv("DB_USER"),
			os.Getenv("DB_PASSWORD"),
			os.Getenv("DB_NAME"),
			os.Getenv("DB_PORT"),
		)

		// 3. Connect to Database
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	}
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	log.Println("✅ Database Connected Successfully!")

	// 4. Auto Migrate (Create tables automatically)

	// 4. Ensure PostGIS extension exists BEFORE migrations (required for geometry types)
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS postgis;").Error; err != nil {
		log.Fatalf("PostGIS extension is required but could not be created: %v\nPlease enable postgis on your hosted DB and re-run the app.", err)
	}

	err = db.AutoMigrate(
		&domain.User{},
		&domain.RiderDocument{},
		&domain.Address{},
		&domain.Rider{},
		&domain.Vehicle{},
		&domain.RiderLocation{},
		&domain.Order{},
		&domain.OrderClaim{},
		&domain.OrderEvent{},
		&domain.Route{},
		&domain.RouteStop{},
		&domain.Payment{},
		&domain.RiderEarning{},
		&domain.PayoutRequest{},
		&domain.SurgeZone{},
		&domain.PromoCode{},
		&domain.PromoUsage{},
		&domain.ChatConversation{},
		&domain.ChatMessage{},
		&domain.SystemConfig{},
		&domain.AdminAuditLog{},
		&domain.DeviceToken{},
		&domain.Notification{},
	)
	if err != nil {
		log.Fatal("Failed to migrate database:", err)
	}

	log.Println("🚀 Database Migrated Successfully!")

	// 5. Ensure PostGIS extension exists (best-effort)
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS postgis;").Error; err != nil {
		// Not fatal — many hosted DBs require superuser for extension creation.
		log.Printf("[WARN] failed to ensure postgis extension: %v\n", err)
	} else {
		log.Println("🗺️ PostGIS extension is present or created.")
	}

	// 6. Spatial (GiST) index on riders.current_location — lets ST_DWithin
	// radius queries skip far-away riders instead of computing exact distance
	// for every online rider. Needed at scale; harmless at small scale.
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_riders_current_location ON riders USING GIST (current_location);").Error; err != nil {
		log.Printf("[WARN] failed to create GiST index on riders.current_location: %v\n", err)
	} else {
		log.Println("📍 GiST index on riders.current_location is present or created.")
	}

	// Save the connection in the global DB variable
	DB = db
}
