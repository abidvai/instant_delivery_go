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

	// find ALL active orders (status 'ASSIGNED', 'PICKED_UP', 'OPEN')
	var orders []domain.Order
	if err := config.DB.Where("status IN ('ASSIGNED', 'PICKED_UP', 'OPEN')").Find(&orders).Error; err != nil {
		fmt.Printf("Error finding active orders: %v\n", err)
		return
	}

	fmt.Printf("Found %d active orders globally\n", len(orders))
	for _, o := range orders {
		fmt.Printf("Deleting order %v\n", o.ID)
		config.DB.Unscoped().Delete(&o) // hard delete for cleanup
		
		// delete associated records
		config.DB.Exec("DELETE FROM order_claims WHERE order_id = ?", o.ID)
		config.DB.Exec("DELETE FROM order_events WHERE order_id = ?", o.ID)
		config.DB.Exec("DELETE FROM routes WHERE order_id = ?", o.ID)
	}

	fmt.Println("Done deleting ALL active orders.")
}
