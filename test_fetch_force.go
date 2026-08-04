package main

import (
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	var r domain.Rider
	config.DB.First(&r)
	if r.UserID.String() == "00000000-0000-0000-0000-000000000000" {
		fmt.Println("No riders")
		return
	}

	config.DB.Model(&r).Update("is_online", true)

	repo := repository.NewOrderRepository(config.DB)
	rows, err := repo.GetOnlineRouteDistances(23.79, 90.40, 23.80, 90.41)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
	} else {
		fmt.Printf("SUCCESS: %d rows returned\n", len(rows))
		for _, row := range rows {
			fmt.Printf("Rider: %s, Distance: %v\n", row.UserID, row.PickupDistanceMeters)
		}
	}
}
