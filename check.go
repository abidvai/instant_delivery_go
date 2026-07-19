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
	var lat, lng float64
	var isOnline bool
	err = db.Raw("SELECT current_lat, current_lng, is_online FROM riders WHERE user_id = 'e900c3e4-1a9e-47dd-bba2-b42013af8e6f'").Row().Scan(&lat, &lng, &isOnline)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Rider location: %f, %f, is_online: %v\n", lat, lng, isOnline)
}
