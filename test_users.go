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

	var users []domain.User
	config.DB.Find(&users)
	for _, u := range users {
		fmt.Println("User:", u.ID, "Phone:", u.Phone, "Role:", u.Role)
	}
}
