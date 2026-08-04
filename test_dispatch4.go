package main

import (
	"encoding/json"
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/websocket"
	"time"
	"github.com/google/uuid"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	hub := websocket.NewHub()

	// ensure rider is online
	var r domain.Rider
	config.DB.First(&r)
	config.DB.Model(&r).Update("is_online", true)

	order := &domain.Order{
		ID:        uuid.New(),
		Status:    "OPEN",
		PickupLat: 23.79,
		PickupLng: 90.40,
		DropLat:   23.80,
		DropLng:   90.41,
	}
	config.DB.Create(order)

	fmt.Println("Dispatching order...")
	
	payload, _ := json.Marshal(map[string]interface{}{
		"order_id": order.ID,
		"fare": 50.0,
		"pickup_address": "Test Pickup",
		"drop_address": "Test Dropoff", // Changed to match dart model
		"distance": 1.5,
	})
	
	msg := websocket.Message{
		Type: "NEW_ORDER",
		Payload: json.RawMessage(payload),
	}

	hub.SendToUser(r.UserID.String(), msg)
	
	time.Sleep(2 * time.Second)
	fmt.Println("Done")
}
