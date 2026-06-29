package main

import (
	"context"
	"log"
	"os"

	"instant_delivery_go/config"
	"instant_delivery_go/internal/app"
	ws "instant_delivery_go/internal/websocket"
	"instant_delivery_go/pkg/middleware"

	"github.com/gin-gonic/gin"
)

func main() {
	// 1. Connect to Database
	config.ConnectDB()

	// 2. Initialize WebSocket Hub
	hub := ws.NewHub()

	// 3. Wire all dependencies via App container
	application := app.New(config.DB, hub)

	// 4. Setup Gin Router
	router := gin.Default()

	// No reverse proxy/load balancer in front of this app yet — trust no
	// proxy headers (X-Forwarded-For etc.) to avoid IP-spoofing via a
	// forged header. If a specific proxy is added later, pass its IP/CIDR
	// here instead of nil.
	if err := router.SetTrustedProxies(nil); err != nil {
		log.Fatalf("failed to configure trusted proxies: %v", err)
	}
	router.Use(middleware.SecurityHeaders())

	router.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message":          "pong! Server is running fine.",
			"ws_riders_online": hub.ConnectedCount(),
		})
	})

	// 5. Register all routes in one call
	application.RegisterRoutes(router)

	// 6. Start background workers (order timeout, etc.)
	application.StartWorkers(context.Background())

	// 7. Start Server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("🚀 Server starting on port %s", port)
	log.Printf("📡 WebSocket: ws://localhost:%s/ws/connect  (Auth: Authorization header)", port)
	router.Run(":" + port)
}
