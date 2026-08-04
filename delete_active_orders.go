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

	// find active orders (status 'ASSIGNED', 'PICKED_UP')
	var orders []domain.Order
	if err := config.DB.Where("rider_id = ? AND status IN ('ASSIGNED', 'PICKED_UP')", r.ID).Find(&orders).Error; err != nil {
		fmt.Printf("Error finding active orders: %v\n", err)
		return
	}

	fmt.Printf("Found %d active orders\n", len(orders))
	for _, o := range orders {
		fmt.Printf("Deleting order %v\n", o.ID)
		config.DB.Unscoped().Delete(&o) // hard delete for cleanup
		
		// delete associated records
		config.DB.Exec("DELETE FROM order_claims WHERE order_id = ?", o.ID)
		config.DB.Exec("DELETE FROM order_events WHERE order_id = ?", o.ID)
		config.DB.Exec("DELETE FROM routes WHERE order_id = ?", o.ID)
	}

	fmt.Println("Done deleting active orders for rider.")
}
