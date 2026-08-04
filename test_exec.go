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

	// get any rider's user_id
	var r domain.Rider
	config.DB.First(&r)
	if r.UserID.String() == "00000000-0000-0000-0000-000000000000" {
		fmt.Println("No riders found")
		return
	}

	repo := repository.NewRiderRepository(config.DB)
	err := repo.UpdateLocation(r.UserID.String(), 23.8, 90.4)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
	} else {
		fmt.Println("SUCCESS")
	}
}
