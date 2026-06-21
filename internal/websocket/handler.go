package websocket

import (
	"net/http"
	"strings"

	"instant_delivery_go/pkg/jwt"

	"github.com/gin-gonic/gin"
	"nhooyr.io/websocket"
)

// ServeWS upgrades an HTTP request to a WebSocket connection.
//
// Authentication reads the JWT from the standard Authorization header:
//
//	Authorization: Bearer <access_token>
//
// Flutter (dart:io) supports custom headers on WebSocket connections,
// so we use the header approach instead of query params.
// Query params appear in server logs and proxy logs — a security risk.
//
// Flutter usage:
//
//	final socket = await WebSocket.connect(
//	  'ws://host/ws/rider',
//	  headers: {'Authorization': 'Bearer $accessToken'},
//	);
//
// Dev/test usage (Postman — non-release mode only):
//
//	ws://localhost:8080/ws/rider?token=<access_token>
//
// GET /ws/rider
func ServeWS(hub *Hub) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. Read token from Authorization header
		authHeader := c.GetHeader("Authorization")

		// Dev-only fallback: accept ?token= query param when not in release mode.
		// Postman WebSocket client cannot send custom headers during the upgrade
		// handshake, so this allows easy local testing.
		// ⚠️  Automatically disabled in production (GIN_MODE=release).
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

		// 2. Validate JWT
		claims, err := jwt.VerifyToken(tokenStr)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		// 3. Must be an access token
		if tokenType, ok := claims["type"].(string); !ok || tokenType != "access" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "access token required"})
			return
		}

		// 4. Extract user identity
		userID, ok := claims["user_id"].(string)
		if !ok || userID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token claims"})
			return
		}

		// 5. Check role (allow riders, customers, and shop owners)
		role, _ := claims["role"].(string)
		if role != "rider" && role != "customer" && role != "shop_owner" {
			c.JSON(http.StatusForbidden, gin.H{"error": "unsupported role for real-time connection"})
			return
		}

		clientRole := "customer"
		if role == "rider" {
			clientRole = "rider"
		}

		// 6. Upgrade HTTP → WebSocket
		conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
			InsecureSkipVerify: true, // lock down OriginPatterns in production
		})
		if err != nil {
			return
		}

		// 7. Register client with the hub
		client := NewClient(userID, clientRole, conn, hub)
		hub.Register(client)

		ctx := c.Request.Context()

		// 8. Run pumps — ReadPump in background, WritePump blocks until disconnect
		go client.ReadPump(ctx)
		client.WritePump(ctx)
	}
}
