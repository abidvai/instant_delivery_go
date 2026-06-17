package middleware

import (
	"net/http"
	"strings"

	"instant_delivery_go/pkg/jwt"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. Get Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			response.Error(c, http.StatusUnauthorized, "Authorization header is missing", nil)
			c.Abort()
			return
		}

		// 2. Extract Token
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			response.Error(c, http.StatusUnauthorized, "Invalid authorization header format", nil)
			c.Abort()
			return
		}
		tokenString := parts[1]

		// 3. Verify Token
		claims, err := jwt.VerifyToken(tokenString)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "Invalid or expired token", nil)
			c.Abort()
			return
		}

		// 4. Ensure it's an access token
		if tokenType, ok := claims["type"].(string); !ok || tokenType != "access" {
			response.Error(c, http.StatusUnauthorized, "Invalid token type, access token required", nil)
			c.Abort()
			return
		}

		// 5. Extract user data and set in context
		userID, ok := claims["user_id"].(string)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "Invalid token claims", nil)
			c.Abort()
			return
		}

		role, ok := claims["role"].(string)
		if !ok {
			role = "user" // default
		}

		c.Set("user_id", userID)
		c.Set("role", role)

		// 6. Continue to next handler
		c.Next()
	}
}
