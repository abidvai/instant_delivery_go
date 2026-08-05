package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"instant_delivery_go/config"
	"instant_delivery_go/internal/repository"
	sharedredis "instant_delivery_go/pkg/redis"
)

// Message is the standard envelope sent over every WebSocket connection.
type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// fanoutChannel is the single Redis Pub/Sub channel every API instance
// subscribes to. A message published by any instance reaches every
// instance; each one then delivers locally only to clients it actually
// holds the live WS connection for. This is what makes SendToUser /
// BroadcastToRiders / BroadcastToAll correct across multiple API instances
// behind a load balancer, not just within one process — without it, an
// instance can only ever reach clients connected to itself.
const fanoutChannel = "ws:fanout"

// fanoutEnvelope is the wire format published to fanoutChannel. target is
// "user:<id>" for SendToUser, "riders" for BroadcastToRiders, or "all" for
// BroadcastToAll.
type fanoutEnvelope struct {
	Target  string  `json:"target"`
	Message Message `json:"message"`
}

// Hub maintains this process's live WebSocket connections and fans messages
// out via Redis Pub/Sub so every API instance stays consistent. Safe for
// concurrent use.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client // userID → client, this instance's connections only
}

func NewHub() *Hub {
	h := &Hub{
		clients: make(map[string]*Client),
	}
	go h.subscribeLoop()
	return h
}

// subscribeLoop runs for the life of the process. Every instance —
// including the one that originally published — runs this same loop and
// delivers to whichever of ITS OWN clients a message is addressed to.
// There's deliberately no separate "local fast path" that bypasses Redis:
// one delivery code path means it can't drift between single- and
// multi-instance behavior.
func (h *Hub) subscribeLoop() {
	ctx := context.Background()
	sub := sharedredis.Client.Subscribe(ctx, fanoutChannel)
	for msg := range sub.Channel() {
		var envelope fanoutEnvelope
		if err := json.Unmarshal([]byte(msg.Payload), &envelope); err != nil {
			continue
		}
		data, err := json.Marshal(envelope.Message)
		if err != nil {
			continue
		}
		switch {
		case strings.HasPrefix(envelope.Target, "user:"):
			h.deliverToUser(strings.TrimPrefix(envelope.Target, "user:"), data)
		case envelope.Target == "riders":
			h.deliverToRiders(data)
		case envelope.Target == "all":
			h.deliverToAll(data)
		}
	}
}

func (h *Hub) publish(envelope fanoutEnvelope) {
	data, err := json.Marshal(envelope)
	if err != nil {
		return
	}
	if err := sharedredis.Client.Publish(context.Background(), fanoutChannel, data).Err(); err != nil {
		fmt.Printf("[WARN] Hub.publish: Redis publish failed: %v\n", err)
	}
}

func (h *Hub) deliverToUser(userID string, data []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if client, ok := h.clients[userID]; ok {
		select {
		case client.send <- data:
		default:
		}
	}
}

func (h *Hub) deliverToRiders(data []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.clients {
		if client.role == "rider" {
			select {
			case client.send <- data:
			default:
				// Client send buffer is full — skip, don't block delivery to others
			}
		}
	}
}

func (h *Hub) deliverToAll(data []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.clients {
		select {
		case client.send <- data:
		default:
		}
	}
}

// Register adds a client to this instance's local registry.
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[client.userID] = client
}

// Unregister removes a client from this instance's local registry. If it's
// a rider's last connection going away, also marks them offline in
// Postgres — otherwise a crashed app / lost signal leaves is_online=true
// pointing at a rider who can't actually receive anything (they'd still be
// dispatched new orders). ReadPump and WritePump both call this in their
// own defer when a connection dies, so existed guards against
// double-firing the DB write.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	_, existed := h.clients[client.userID]
	delete(h.clients, client.userID)
	h.mu.Unlock()

	if existed && client.role == "rider" {
		riderRepo := repository.NewRiderRepository(config.DB)
		rider, err := riderRepo.GetRiderByUserID(client.userID)
		if err == nil {
			hasActive, _ := riderRepo.HasActiveOrders(rider.ID)
			if !hasActive {
				if err := riderRepo.SetOffline(client.userID); err != nil {
					fmt.Printf("[WARN] Hub.Unregister: SetOffline error for rider %s: %v\n", client.userID, err)
				}
			} else {
				fmt.Printf("[INFO] Hub.Unregister: Rider %s disconnected but has active orders, keeping online\n", client.userID)
			}
		} else {
			if err := riderRepo.SetOffline(client.userID); err != nil {
				fmt.Printf("[WARN] Hub.Unregister: SetOffline error for rider %s: %v\n", client.userID, err)
			}
		}
	}
}

// BroadcastToAll sends a message to every connected client across every API
// instance (customer, rider, etc.).
func (h *Hub) BroadcastToAll(msg Message) {
	h.publish(fanoutEnvelope{Target: "all", Message: msg})
}

// BroadcastToRiders sends a message to every connected rider across every
// API instance.
func (h *Hub) BroadcastToRiders(msg Message) {
	h.publish(fanoutEnvelope{Target: "riders", Message: msg})
}

// SendToUser sends a message to one specific user, regardless of which API
// instance actually holds their live connection.
func (h *Hub) SendToUser(userID string, msg Message) {
	h.publish(fanoutEnvelope{Target: "user:" + userID, Message: msg})
}

// ConnectedCount returns how many clients are connected to *this* instance
// — not a cluster-wide count, since each instance only knows its own.
func (h *Hub) ConnectedCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
