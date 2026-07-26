package main

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	_ = godotenv.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgresql://neondb_owner:npg_SV4bUYarKu9l@ep-bitter-block-aovjddrp-pooler.c-2.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	fmt.Println("Starting database cleanup of orders and rider routes...")

	queries := []string{
		"DELETE FROM chat_messages",
		"DELETE FROM chat_conversations",
		"DELETE FROM rider_earnings",
		"DELETE FROM rider_locations WHERE order_id IS NOT NULL",
		"DELETE FROM route_stops",
		"DELETE FROM routes",
		"DELETE FROM order_claims",
		"DELETE FROM order_events",
		"DELETE FROM payments",
		"DELETE FROM promo_usages",
		"DELETE FROM orders",
		"UPDATE riders SET status = 'offline', is_online = false, became_idle_at = CURRENT_TIMESTAMP",
	}

	for _, q := range queries {
		res := db.Exec(q)
		if res.Error != nil {
			log.Fatalf("Error executing [%s]: %v\n", q, res.Error)
		}
		fmt.Printf("Executed [%s] — Rows affected: %d\n", q, res.RowsAffected)
	}

	fmt.Println("\nSuccessfully cleared all orders, claims, routes, stops, and reset rider status to offline/idle!")
}
