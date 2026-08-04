package main

import (
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	fmt.Println("Wiping all orders completely...")
	config.DB.Exec("DELETE FROM route_stops")
	config.DB.Exec("DELETE FROM routes")
	config.DB.Exec("DELETE FROM order_claims")
	config.DB.Exec("DELETE FROM order_events")
	config.DB.Exec("DELETE FROM orders")
	fmt.Println("Done")
}
