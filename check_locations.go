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
	godotenv.Load()
	db, err := gorm.Open(postgres.Open(os.Getenv("DATABASE_URL")), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	// Check Rider Location
	var rLat, rLng float64
	var rOnline bool
	err = db.Raw("SELECT current_lat, current_lng, is_online FROM riders LIMIT 1").Row().Scan(&rLat, &rLng, &rOnline)
	if err != nil {
		fmt.Printf("Rider Error: %v\n", err)
	} else {
		fmt.Printf("Rider Location: %f, %f (Online: %v)\n", rLat, rLng, rOnline)
	}

	// Check Customer Recent Order Location
	var pickupLat, pickupLng, dropLat, dropLng float64
	err = db.Raw("SELECT pickup_lat, pickup_lng, drop_lat, drop_lng FROM orders ORDER BY created_at DESC LIMIT 1").Row().Scan(&pickupLat, &pickupLng, &dropLat, &dropLng)
	if err != nil {
		fmt.Printf("Order Error: %v\n", err)
	} else {
		fmt.Printf("Last Order Pickup: %f, %f\n", pickupLat, pickupLng)
		fmt.Printf("Last Order Drop: %f, %f\n", dropLat, dropLng)
	}
}
