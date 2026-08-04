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

	oID := "8432c9f8-c3c0-42d6-ac59-24c0ca90c1e2" // id from the constraint failure earlier
	var o domain.Order
	if err := config.DB.Where("id = ?", oID).First(&o).Error; err == nil {
		fmt.Printf("Deleting order %v\n", o.ID)
		config.DB.Unscoped().Delete(&o)
		config.DB.Exec("DELETE FROM order_claims WHERE order_id = ?", o.ID)
		config.DB.Exec("DELETE FROM order_events WHERE order_id = ?", o.ID)
		config.DB.Exec("DELETE FROM routes WHERE order_id = ?", o.ID)
	}
	
	oID2 := "1acb0be8-09f7-40f6-ad5f-879fe5499225" // another failed one
	var o2 domain.Order
	if err := config.DB.Where("id = ?", oID2).First(&o2).Error; err == nil {
		fmt.Printf("Deleting order %v\n", o2.ID)
		config.DB.Unscoped().Delete(&o2)
		config.DB.Exec("DELETE FROM order_claims WHERE order_id = ?", o2.ID)
		config.DB.Exec("DELETE FROM order_events WHERE order_id = ?", o2.ID)
		config.DB.Exec("DELETE FROM routes WHERE order_id = ?", o2.ID)
	}

	fmt.Println("Done")
}
