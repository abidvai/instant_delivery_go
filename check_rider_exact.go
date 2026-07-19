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

	var rLat, rLng float64
	err = db.Raw("SELECT current_lat, current_lng FROM riders WHERE user_id = 'e900c3e4-1a9e-47dd-bba2-b42013af8e6f'").Row().Scan(&rLat, &rLng)
	if err != nil {
		fmt.Printf("Rider Error: %v\n", err)
	} else {
		fmt.Printf("Exact Rider Location: %f, %f\n", rLat, rLng)
	}
}
