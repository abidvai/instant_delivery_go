package main

import (
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	var u domain.User
	if err := config.DB.Where("phone = ?", "+8801560067914").First(&u).Error; err != nil {
		fmt.Printf("Error finding user: %v\n", err)
		return
	}

	fmt.Printf("Found user: %v\n", u.ID)

	var r domain.Rider
	if err := config.DB.Where("user_id = ?", u.ID).First(&r).Error; err != nil {
		fmt.Printf("Error finding rider: %v\n", err)
		return
	}

	fmt.Printf("Found rider: %v\n", r.ID)

	// WIPE ALL ORDERS. It's a test environment anyway.
	fmt.Println("Wiping all orders...")
	config.DB.Exec("DELETE FROM route_stops")
	config.DB.Exec("DELETE FROM routes")
	config.DB.Exec("DELETE FROM order_claims")
	config.DB.Exec("DELETE FROM order_events")
	config.DB.Exec("DELETE FROM payments")
	config.DB.Exec("DELETE FROM orders")

	fmt.Println("Done")
}
