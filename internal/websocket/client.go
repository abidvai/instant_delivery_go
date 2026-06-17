package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"nhooyr.io/websocket"
)

const (
	writeTimeout = 10 * time.Second
	sendBufSize  = 64 // buffered messages per client
)

// Client represents a single connected rider.
type Client struct {
	userID string
	conn   *websocket.Conn
	hub    *Hub
	send   chan []byte // outbound messages
}

func NewClient(userID string, conn *websocket.Conn, hub *Hub) *Client {
	return &Client{
		userID: userID,
		conn:   conn,
		hub:    hub,
		send:   make(chan []byte, sendBufSize),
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

// ReadPump reads incoming messages from the rider.
// Currently handles location update pings.
// Runs in its own goroutine.
func (c *Client) ReadPump(ctx context.Context) {
	defer func() {
		c.hub.Unregister(c)
	}()

	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}

		var msg map[string]interface{}
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}

		// Log incoming message type for now
		if msgType, ok := msg["type"].(string); ok {
			fmt.Printf("[WS] Received '%s' from rider %s\n", msgType, c.userID)
		}
	}
}
