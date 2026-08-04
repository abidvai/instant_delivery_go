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

	var r domain.Rider
	config.DB.First(&r)
	if r.UserID.String() == "00000000-0000-0000-0000-000000000000" {
		fmt.Println("No riders found")
		return
	}

	if r.CurrentLocation == nil {
		fmt.Println("CurrentLocation is NULL")
	} else {
		fmt.Println("CurrentLocation is SET:", *r.CurrentLocation)
	}
}
