//go:build ignore

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"instant_delivery_go/pkg/jwt"
	"nhooyr.io/websocket"
)

type User struct {
	ID    uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()"`
	Phone string
	Role  string
}

type CreateOrderRequest struct {
	PickupLat     float64 `json:"pickup_lat"`
	PickupLng     float64 `json:"pickup_lng"`
	DropLat       float64 `json:"drop_lat"`
	DropLng       float64 `json:"drop_lng"`
	ParcelType    string  `json:"parcel_type"`
	PaymentMethod string  `json:"payment_method"`
}

func main() {
	_ = godotenv.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgresql://neondb_owner:npg_SV4bUYarKu9l@ep-bitter-block-aovjddrp-pooler.c-2.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("DB connect error: ", err)
	}

	var customer User
	if err := db.Where("role = ?", "customer").First(&customer).Error; err != nil {
		log.Fatal("No customer found: ", err)
	}

	var rider User
	if err := db.Where("role = ?", "rider").First(&rider).Error; err != nil {
		log.Fatal("No rider found: ", err)
	}

	// Make rider idle by completing their active orders
	db.Exec("UPDATE order_claims SET status = 'DELIVERED' WHERE rider_id = (SELECT id FROM riders WHERE user_id = ?)", rider.ID.String())

	// Make ALL riders offline so no one else gets the order
	db.Exec("UPDATE riders SET is_online = false, status = 'offline'")

	// Make our rider online and close
	db.Exec("UPDATE riders SET is_online = true, status = 'online', current_lat = 23.793, current_lng = 90.413, current_location = ST_SetSRID(ST_MakePoint(90.413, 23.793), 4326), became_idle_at = NOW() - INTERVAL '1 hour' WHERE user_id = ?", rider.ID.String())


	fmt.Printf("Using Customer: %s\n", customer.ID)
	fmt.Printf("Using Rider: %s\n", rider.ID)

	customerToken, _, err := jwt.GenerateToken(customer.ID, customer.Role)
	if err != nil {
		log.Fatal(err)
	}
	riderToken, _, err := jwt.GenerateToken(rider.ID, rider.Role)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	wsURL := fmt.Sprintf("ws://localhost:8080/ws/connect?token=%s", riderToken)
	c, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		log.Fatalf("Failed to connect websocket for rider: %v", err)
	}
	defer c.Close(websocket.StatusInternalError, "closing")
	fmt.Println("Rider websocket connected!")

	msgChan := make(chan []byte)
	go func() {
		for {
			_, msg, err := c.Read(context.Background())
			if err != nil {
				return
			}
			msgChan <- msg
		}
	}()

	time.Sleep(1 * time.Second)

	orderReq := CreateOrderRequest{
		PickupLat:     23.7931,
		PickupLng:     90.4131,
		DropLat:       23.795,
		DropLng:       90.415,
		ParcelType:    "DOCUMENT",
		PaymentMethod: "COD",
	}
	bodyBytes, _ := json.Marshal(orderReq)
	req, _ := http.NewRequest("POST", "http://localhost:8080/api/orders", bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer "+customerToken)
	req.Header.Set("Content-Type", "application/json")

	fmt.Println("Customer placing order...")
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	fmt.Printf("Order creation response status: %d\n", resp.StatusCode)
	fmt.Printf("Order creation response body: %s\n", string(respBody))

	// Wait up to 10 seconds for the WS message
	select {
	case msg := <-msgChan:
		fmt.Printf("\n--- RIDER RECEIVED WS MSG ---\n%s\n-----------------------------\n", string(msg))
	case <-time.After(10 * time.Second):
		fmt.Println("\n--- RIDER DID NOT RECEIVE WS MSG WITHIN 10 SECONDS ---")
	}
	c.Close(websocket.StatusNormalClosure, "")
}
