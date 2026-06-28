package websocket

import (
	"encoding/json"
	"fmt"
	"sync"

	"instant_delivery_go/config"
	"instant_delivery_go/internal/repository"
)

// Message is the standard envelope sent over every WebSocket connection.
type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// Hub maintains all active rider WebSocket connections and broadcasts messages.
// It is safe for concurrent use.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client // riderUserID → client
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*Client),
	}
}

// Register adds a rider client to the hub.
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[client.userID] = client
}

// Unregister removes a client from the hub. If it's a rider's last
// connection going away, also marks them offline in Postgres — otherwise a
// crashed app / lost signal leaves is_online=true pointing at a rider who
// can't actually receive anything (they'd still be dispatched new orders).
// ReadPump and WritePump both call this in their own defer when a
// connection dies, so existed guards against double-firing the DB write.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	_, existed := h.clients[client.userID]
	delete(h.clients, client.userID)
	h.mu.Unlock()

	if existed && client.role == "rider" {
		if err := repository.NewRiderRepository(config.DB).SetOffline(client.userID); err != nil {
			fmt.Printf("[WARN] Hub.Unregister: SetOffline error for rider %s: %v\n", client.userID, err)
		}
	}
}

// BroadcastToAll sends a message to every connected client (customer, rider, etc.).
func (h *Hub) BroadcastToAll(msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.clients {
		select {
		case client.send <- data:
		default:
			// Client send buffer is full — skip, don't block broadcast
		}
	}
}

// BroadcastToRiders sends a message to all connected clients who have the "rider" role and are online.
func (h *Hub) BroadcastToRiders(msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.clients {
		if client.role == "rider" && client.isOnline {
			select {
			case client.send <- data:
			default:
				// Client send buffer is full — skip
			}
		}
	}
}

// SetRiderOnlineStatus updates the in-memory online status of a rider client if they are connected.
func (h *Hub) SetRiderOnlineStatus(userID string, isOnline bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if client, ok := h.clients[userID]; ok && client.role == "rider" {
		client.isOnline = isOnline
	}
}

// SendToUser sends a message to a specific connected user (rider or customer) by their userID.
func (h *Hub) SendToUser(userID string, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if client, ok := h.clients[userID]; ok {
		select {
		case client.send <- data:
		default:
		}
	}
}

// ConnectedCount returns how many clients are currently connected.
func (h *Hub) ConnectedCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
