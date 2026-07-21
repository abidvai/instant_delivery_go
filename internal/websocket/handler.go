package websocket

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"instant_delivery_go/config"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/jwt"
	"instant_delivery_go/pkg/wsticket"

	"github.com/gin-gonic/gin"
	"nhooyr.io/websocket"
)

// allowedOriginPatterns reads ALLOWED_ORIGINS (comma-separated, e.g.
// "https://app.example.com,https://admin.example.com") and returns the
// host[:port] patterns nhooyr.io/websocket.AcceptOptions.OriginPatterns
// expects (scheme stripped — the library matches host only). Only
// matters for browser clients, which always send an Origin header;
// Flutter/Postman connections send none, and the library always allows
// those through regardless of this list (nothing to compare against) —
// see AcceptOptions docs: "the request host is always authorized."
func allowedOriginPatterns() []string {
	raw := os.Getenv("ALLOWED_ORIGINS")
	if raw == "" {
		return nil
	}
	var patterns []string
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimSpace(o)
		o = strings.TrimPrefix(o, "https://")
		o = strings.TrimPrefix(o, "http://")
		if o != "" {
			patterns = append(patterns, o)
		}
	}
	return patterns
}

// ServeWS upgrades an HTTP request to a WebSocket connection.
//
// Authentication has three paths, tried in this order:
//
//  1. ?ticket=<ticket> — short-lived, single-use, issued by GET /api/ws-ticket.
//     This is the browser-safe path: browsers can't set custom headers on a
//     WS handshake, so a real JWT can never go in this URL — only an opaque,
//     30-second, one-time ticket that's useless to anyone who sees it in a
//     server/proxy log after the fact. Works in every mode, not just dev.
//  2. Authorization: Bearer <access_token> header — what Flutter (dart:io)
//     uses, since it *can* set custom headers on the WS handshake.
//  3. ?token=<access_token> — dev-only fallback (disabled when
//     GIN_MODE=release) purely so Postman, which can't send custom headers
//     on the handshake either, can connect for local testing. Unlike the
//     ticket path, this puts the real JWT in the URL — that's exactly why
//     it's dev-only.
//
// Flutter usage:
//
//	final socket = await WebSocket.connect(
//	  'ws://host/ws/connect',
//	  headers: {'Authorization': 'Bearer $accessToken'},
//	);
//
// Browser usage:
//
//	const { ticket } = await (await fetch('/api/ws-ticket', {
//	  headers: { Authorization: `Bearer ${accessToken}` },
//	})).json();
//	const ws = new WebSocket(`wss://host/ws/connect?ticket=${ticket}`);
//
// Dev/test usage (Postman — non-release mode only):
//
//	ws://localhost:8080/ws/connect?token=<access_token>
//
// GET /ws/connect
func ServeWS(hub *Hub) gin.HandlerFunc {
	return func(c *gin.Context) {
		var userID, role string

		// 1. Ticket path (browser-safe, works in every mode).
		if ticket := c.Query("ticket"); ticket != "" {
			uid, r, ok := wsticket.Consume(ticket)
			if !ok {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired ticket"})
				return
			}
			userID, role = uid, r
		} else {
			// 2. Authorization header (Flutter), or 3. dev-only ?token= fallback.
			authHeader := c.GetHeader("Authorization")

			// ⚠️  Automatically disabled in production (GIN_MODE=release) — this
			// path puts the real JWT in the URL, unlike the ticket path above.
			if authHeader == "" && gin.Mode() != gin.ReleaseMode {
				if t := c.Query("token"); t != "" {
					authHeader = "Bearer " + t
				}
			}

			if authHeader == "" {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header is missing"})
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid Authorization header format, expected: Bearer <token>"})
				return
			}
			tokenStr := parts[1]

			claims, err := jwt.VerifyToken(tokenStr)
			if err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
				return
			}
			if tokenType, ok := claims["type"].(string); !ok || tokenType != "access" {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "access token required"})
				return
			}
			uid, ok := claims["user_id"].(string)
			if !ok || uid == "" {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token claims"})
				return
			}
			userID = uid
			role, _ = claims["role"].(string)
		}

		// Check role (allow riders, customers, and shop owners)
		if role != "rider" && role != "customer" && role != "shop_owner" {
			c.JSON(http.StatusForbidden, gin.H{"error": "unsupported role for real-time connection"})
			return
		}

		clientRole := "customer"
		if role == "rider" {
			clientRole = "rider"
		}

		// 6. Upgrade HTTP → WebSocket — browser connections are only accepted
		// from the request's own host or an origin listed in ALLOWED_ORIGINS;
		// non-browser clients (no Origin header at all) are unaffected.
		conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
			OriginPatterns: allowedOriginPatterns(),
		})
		if err != nil {
			return
		}

		// 7. Register client with the hub
		client := NewClient(userID, clientRole, conn, hub)
		hub.Register(client)

		// 7a. If it's a rider, mark them online in Postgres so the dispatch
		// system (which queries is_online = true) can find them immediately.
		// Unregister already handles the mirror: marking offline on disconnect.
		if clientRole == "rider" {
			if err := repository.NewRiderRepository(config.DB).SetOnlineStatus(userID, true); err != nil {
				fmt.Printf("[WARN] ServeWS: SetOnlineStatus error for rider %s: %v\n", userID, err)
			}
		}

		ctx := c.Request.Context()

		// 8. Run pumps — ReadPump in background, WritePump blocks until disconnect
		go client.ReadPump(ctx)
		client.WritePump(ctx)
	}
}
