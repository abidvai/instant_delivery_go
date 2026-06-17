package otp

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

const otpExpiry = 10 * time.Minute

var rdb *redis.Client

func init() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	rdb = redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       0,
	})
}

// Generate creates a 4-digit OTP stored in Redis under the given key.
// Key convention (callers are responsible):
//   - Signup phone verification : "signup:<phone>"
//   - Delivery confirmation     : "delivery:<orderID>"
//
// OTP expires after 10 minutes and is deleted on first successful Verify.
func Generate(key string) (string, error) {
	code := fmt.Sprintf("%04d", rand.Intn(10000))

	ctx := context.Background()
	if err := rdb.Set(ctx, key, code, otpExpiry).Err(); err != nil {
		return "", fmt.Errorf("failed to store OTP: %w", err)
	}
	return code, nil
}

// Verify checks if the submitted code matches the OTP stored under key.
// Returns true + deletes the key on match (one-time use).
// Returns false (no error) on mismatch.
// Returns an error if the OTP has expired or Redis is unavailable.
func Verify(key, submittedCode string) (bool, error) {
	ctx := context.Background()

	stored, err := rdb.Get(ctx, key).Result()
	if err == redis.Nil {
		return false, fmt.Errorf("OTP expired or not found")
	}
	if err != nil {
		return false, fmt.Errorf("failed to retrieve OTP: %w", err)
	}

	if stored != submittedCode {
		return false, nil // wrong code — caller returns "incorrect OTP"
	}

	rdb.Del(ctx, key) // one-time use
	return true, nil
}
