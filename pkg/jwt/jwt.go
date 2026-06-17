package jwt

import (
	"errors"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var secretKey = []byte(os.Getenv("JWT_SECRET"))

func init() {
	if len(secretKey) == 0 {
		secretKey = []byte("super-secret-key-change-this-in-production")
	}
}

// GenerateToken generates a JWT access token for a given user ID and role
func GenerateToken(userID uuid.UUID, role string) (string, time.Time, error) {
	expirationTime := time.Now().Add(time.Hour * 24) // 24 hours expiration for access token
	claims := jwt.MapClaims{
		"user_id": userID.String(),
		"role":    role,
		"exp":     expirationTime.Unix(),
		"iat":     time.Now().Unix(),
		"type":    "access",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(secretKey)
	return tokenString, expirationTime, err
}

// GenerateRefreshToken generates a JWT refresh token
func GenerateRefreshToken(userID uuid.UUID) (string, time.Time, error) {
	expirationTime := time.Now().Add(time.Hour * 24 * 7) // 7 days expiration for refresh token
	claims := jwt.MapClaims{
		"user_id": userID.String(),
		"exp":     expirationTime.Unix(),
		"iat":     time.Now().Unix(),
		"type":    "refresh",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(secretKey)
	return tokenString, expirationTime, err
}

// VerifyToken verifies the JWT token and returns the claims
func VerifyToken(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Validate the alg is what you expect
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secretKey, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}
