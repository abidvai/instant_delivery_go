package main

import (
	"fmt"
	"log"
	"time"

	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
)

func main() {
	// Connect to Database
	config.ConnectDB()

	repo := repository.NewPromoRepo(config.DB)

	var admin domain.User
	config.DB.First(&admin)

	promo := &domain.PromoCode{
		Code:           "CHOLOFAIR",
		DiscountType:   "FLAT",
		DiscountValue:  50,
		MaxDiscount:    50,
		MinOrderValue:  100,
		MaxUses:        1000,
		MaxUsesPerUser: 3,
		ValidFrom:      time.Now().Add(-24 * time.Hour),     // Valid from yesterday
		ValidUntil:     time.Now().Add(30 * 24 * time.Hour), // Valid for 30 days
		IsActive:       true,
		CreatedBy:      admin.ID,
	}

	err := repo.CreatePromo(promo)
	if err != nil {
		log.Fatalf("Failed to create promo: %v", err)
	}

	fmt.Println("Successfully created test promo: CHOLOFAIR")
}
