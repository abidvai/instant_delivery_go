package main

import (
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	// WIPE ALL ORDERS. It's a test environment anyway.
	fmt.Println("Wiping all orders...")
	config.DB.Exec("DELETE FROM order_claims")
	config.DB.Exec("DELETE FROM order_events")
	config.DB.Exec("DELETE FROM routes")
	config.DB.Exec("DELETE FROM orders")

	fmt.Println("Done")
}
