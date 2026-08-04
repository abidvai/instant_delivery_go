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

	var r domain.Rider
	config.DB.Where("user_id = 'ac4243ee-ac73-4d63-9be0-43dd79be01dc'").First(&r)

	fmt.Println("Dispatching final test order to rider", r.UserID)
	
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

	time.Sleep(1 * time.Second)

	hub.SendToUser(r.UserID.String(), msg)
	
	time.Sleep(1 * time.Second)
	fmt.Println("Done")
}
