package websocket

import (
	"context"
	"encoding/json"
	"time"

	"nhooyr.io/websocket"

	"instant_delivery_go/config"
	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
)

const (
	writeTimeout = 10 * time.Second
	sendBufSize  = 64 // buffered messages per client
)

// Client represents a single connected user (customer, shop_owner, or rider).
type Client struct {
	userID   string
	role     string // "customer" or "rider"
	conn     *websocket.Conn
	hub      *Hub
	send     chan []byte // outbound messages
	isOnline bool        // is the rider currently online?
}

func NewClient(userID string, role string, conn *websocket.Conn, hub *Hub) *Client {
	isOnline := false
	if role == "rider" {
		var r domain.Rider
		if err := config.DB.Where("user_id = ?", userID).First(&r).Error; err == nil {
			isOnline = r.IsOnline
		}
	}
	return &Client{
		userID:   userID,
		role:     role,
		conn:     conn,
		hub:      hub,
		send:     make(chan []byte, sendBufSize),
		isOnline: isOnline,
	}
}

// WritePump drains the send channel and writes messages to the WebSocket.
// Runs in its own goroutine. Cleans up when done.
func (c *Client) WritePump(ctx context.Context) {
	defer func() {
		c.hub.Unregister(c)
		c.conn.Close(websocket.StatusNormalClosure, "connection closed")
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case data, ok := <-c.send:
			if !ok {
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.conn.Write(writeCtx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

// ReadPump reads incoming messages from the client.
// Handles location update pings from riders and forwards them to active customers.
// Runs in its own goroutine.
func (c *Client) ReadPump(ctx context.Context) {
	defer func() {
		c.hub.Unregister(c)
	}()

	riderRepo := repository.NewRiderRepository(config.DB)
	orderRepo := repository.NewOrderRepository(config.DB)

	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}

		var msg Message
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}

		// Handle location updates from riders
		if msg.Type == "UPDATE_LOCATION" && c.role == "rider" {
			var locReq struct {
				Lat     float64 `json:"lat"`
				Lng     float64 `json:"lng"`
				Speed   float64 `json:"speed,omitempty"`
				Heading float64 `json:"heading,omitempty"`
				OrderID string  `json:"order_id,omitempty"`
			}
			if err := json.Unmarshal(msg.Payload, &locReq); err != nil {
				continue
			}

			// Same repository methods as the REST PUT /api/rider/location fallback
			// (internal/service/rider_service.go UpdateLocation) — the two
			// transports can never drift on what a location update actually does.
			riderRepo.UpdateLocation(c.userID, locReq.Lat, locReq.Lng)

			// If there is an active order_id, forward the location to the customer
			// and append to the order's GPS trail (admin dispute/audit history) —
			// logged only while actively delivering, not on every idle ping.
			if locReq.OrderID != "" {
				if customerID, err := orderRepo.GetOrderCustomerID(locReq.OrderID); err == nil && customerID != "" {
					c.hub.SendToUser(customerID, Message{
						Type:    "RIDER_LOCATION_UPDATE",
						Payload: data,
					})
				}
				orderRepo.AppendRiderLocationHistory(locReq.OrderID, c.userID, locReq.Lat, locReq.Lng, locReq.Speed, locReq.Heading)
			}
		}
	}
}
