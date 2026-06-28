// Package wsticket issues short-lived, single-use tickets so a browser
// client — which can't set custom headers on a WebSocket handshake — can
// authenticate ws/connect without ever putting a real JWT in a URL or query
// string that server/proxy logs would capture. The Flutter app doesn't need
// this; it sends the JWT directly as an Authorization header on the
// handshake, which browsers can't do.
package wsticket

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	sharedredis "instant_delivery_go/pkg/redis"
)

// ticketTTL is deliberately short — the gap between issuing a ticket and
// using it to connect is normally milliseconds (one REST call immediately
// followed by one WS connect), so this only matters as a safety margin for
// network hiccups, not normal usage.
const ticketTTL = 30 * time.Second

func key(ticket string) string {
	return "ws_ticket:" + ticket
}

// Generate creates a ticket for userID/role and stores it in Redis. The
// ticket itself is an opaque random string with no decodable relationship
// to the user — unlike a JWT, finding it tells you nothing without also
// having it looked up server-side before it's consumed or expires.
func Generate(userID, role string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed to generate ticket: %w", err)
	}
	ticket := hex.EncodeToString(buf)

	value := userID + ":" + role
	if err := sharedredis.Client.Set(context.Background(), key(ticket), value, ticketTTL).Err(); err != nil {
		return "", fmt.Errorf("failed to store ticket: %w", err)
	}
	return ticket, nil
}

// Consume looks up a ticket and atomically deletes it in the same Redis
// round-trip (GETDEL) — single-use, so a ticket seen twice (logged,
// replayed, whatever) only ever works the first time. ok=false if the
// ticket doesn't exist, already expired, or was already consumed.
func Consume(ticket string) (userID, role string, ok bool) {
	value, err := sharedredis.Client.GetDel(context.Background(), key(ticket)).Result()
	if err != nil || value == "" {
		return "", "", false
	}
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}
