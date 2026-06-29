package jwt

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

var (
	secretKey     []byte
	secretKeyOnce sync.Once
)

// getSecretKey reads JWT_SECRET lazily, on first actual token operation
// rather than at package-init time. This matters because package-level
// vars/init() run before main() does — and main() is what calls
// godotenv.Load() (see config.ConnectDB) — so reading the env eagerly would
// always miss a JWT_SECRET set only in .env. Refuses to start with a
// default secret: a known fallback compiled into public source is the same
// as having no secret at all.
func getSecretKey() []byte {
	secretKeyOnce.Do(func() {
		_ = godotenv.Load()
		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			log.Fatal("JWT_SECRET environment variable must be set — refusing to start with an insecure default secret")
		}
		secretKey = []byte(secret)
	})
	return secretKey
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
	tokenString, err := token.SignedString(getSecretKey())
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
	tokenString, err := token.SignedString(getSecretKey())
	return tokenString, expirationTime, err
}

// VerifyToken verifies the JWT token and returns the claims
func VerifyToken(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Validate the alg is what you expect
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return getSecretKey(), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

// TokenHash returns a SHA-256 hex digest of a token string — used as a
// Redis key when blocklisting a revoked refresh token, so the raw token
// itself never sits in Redis (visible to MONITOR, key dumps, etc.), the
// same reasoning as never storing a plaintext password.
func TokenHash(tokenString string) string {
	sum := sha256.Sum256([]byte(tokenString))
	return hex.EncodeToString(sum[:])
}
