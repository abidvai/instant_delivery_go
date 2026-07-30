//go:build ignore

package main

import (
	"fmt"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type Rider struct {
	UserID          string
	IsOnline        bool
	CurrentLat      float64
	CurrentLng      float64
}

func main() {
	dsn := "postgresql://neondb_owner:npg_SV4bUYarKu9l@ep-bitter-block-aovjddrp-pooler.c-2.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	var riders []Rider
	db.Raw("SELECT user_id, is_online, current_lat, current_lng FROM riders").Scan(&riders)
	
	fmt.Printf("Total Riders: %d\n", len(riders))
	for _, r := range riders {
		fmt.Printf("Rider %s: Online=%v, Lat=%f, Lng=%f\n", r.UserID, r.IsOnline, r.CurrentLat, r.CurrentLng)
		
		var hasLocation bool
		db.Raw("SELECT current_location IS NOT NULL FROM riders WHERE user_id = ?", r.UserID).Scan(&hasLocation)
		fmt.Printf("  has_location_fix=%v\n", hasLocation)
	}
}
