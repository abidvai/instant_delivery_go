package main

import (
	"fmt"
	"instant_delivery_go/config"
	"instant_delivery_go/internal/repository"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	orderRepo := repository.NewOrderRepository(config.DB)

	pickupLat, pickupLng := 23.79, 90.40
	dropLat, dropLng := 23.80, 90.41

	fmt.Printf("Searching riders near %f, %f...\n", pickupLat, pickupLng)

	start := time.Now()
	rows, err := orderRepo.GetOnlineRouteDistances(pickupLat, pickupLng, dropLat, dropLng)
	fmt.Printf("Query took %v\n", time.Since(start))

	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("Found %d online riders.\n", len(rows))
	for i, r := range rows {
		fmt.Printf("[%d] UserID: %s, HasFix: %v, HasRoute: %v, Dist: %f\n", i, r.UserID, r.HasLocationFix, r.HasActiveRoute, r.PickupDistanceMeters)
	}
}
