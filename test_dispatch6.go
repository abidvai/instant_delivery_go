package main

import (
	"encoding/json"
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/websocket"
	"time"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	hub := websocket.NewHub()

	// ensure rider is online
	var r domain.Rider
	config.DB.First(&r)
	config.DB.Model(&r).Update("is_online", true)

	fmt.Println("Dispatching mock order to rider", r.UserID)
	
	payload, _ := json.Marshal(map[string]interface{}{
		"order_id": "test-order-id-1234",
		"fare": 50.0,
		"pickup_address": "Test Pickup",
		"drop_address": "Test Dropoff",
		"distance": 1.5,
	})
	
	msg := websocket.Message{
		Type: "NEW_ORDER",
		Payload: json.RawMessage(payload),
	}

	// Wait a moment for app to be ready (just in case)
	time.Sleep(2 * time.Second)

	hub.SendToUser(r.UserID.String(), msg)
	
	time.Sleep(2 * time.Second)
	fmt.Println("Done")
}
