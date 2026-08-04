package main

import (
	"fmt"
	"github.com/joho/godotenv"
	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/internal/websocket"
	"time"
	"github.com/google/uuid"
)

func main() {
	godotenv.Load(".env")
	config.ConnectDB()

	hub := websocket.NewHub()
	
	notifRepo := repository.NewNotificationRepository(config.DB)
	notifService := service.NewNotificationService(notifRepo, nil)
	
	orderRepo := repository.NewOrderRepository(config.DB)
	configRepo := repository.NewConfigRepository(config.DB)
	
	orderService := service.NewOrderService(orderRepo, hub, notifService, configRepo)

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
	orderService.DispatchNewOrderForTest(order)
	time.Sleep(5 * time.Second)
	fmt.Println("Done waiting for batch window.")
}
