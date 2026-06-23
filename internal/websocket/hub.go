package websocket

import (
	"encoding/json"
	"sync"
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

// Unregister removes a rider client from the hub.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, client.userID)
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

// GetOnlineRiderUserIDs returns the userIDs of all currently connected, online riders.
func (h *Hub) GetOnlineRiderUserIDs() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	ids := make([]string, 0, len(h.clients))
	for _, client := range h.clients {
		if client.role == "rider" && client.isOnline {
			ids = append(ids, client.userID)
		}
	}
	return ids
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
