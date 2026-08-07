package otp

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	otpExpiry   = 10 * time.Minute
	maxAttempts = 5 // wrong guesses allowed before the OTP is invalidated
)

var rdb *redis.Client

func init() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}

	if len(addr) > 8 && (addr[:8] == "redis://" || addr[:9] == "rediss://") {
		opt, _ := redis.ParseURL(addr)
		rdb = redis.NewClient(opt)
	} else {
		rdb = redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       0,
		})
	}
}

func attemptsKey(key string) string {
	return "otp_attempts:" + key
}

// Generate creates a 4-digit OTP stored in Redis under the given key.
// Key convention (callers are responsible):
//   - Signup phone verification : "signup:<phone>"
//   - Delivery confirmation     : "delivery:<orderID>"
//
// OTP expires after 10 minutes and is deleted on first successful Verify.
func Generate(key string) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", fmt.Errorf("failed to generate OTP: %w", err)
	}
	code := fmt.Sprintf("%04d", n.Int64())

	ctx := context.Background()
	if err := rdb.Set(ctx, key, code, otpExpiry).Err(); err != nil {
		return "", fmt.Errorf("failed to store OTP: %w", err)
	}
	// A fresh OTP gets a fresh attempt budget — without this, attempts left
	// over from a still-live previous OTP (re-requested before expiry)
	// would unfairly carry over.
	rdb.Del(ctx, attemptsKey(key))
	return code, nil
}

// Peek reads the current OTP stored under key without consuming it.
// Returns ("", nil) if the key does not exist (OTP expired or never generated).
// Safe to call on every poll tick — does not modify attempt counters.
func Peek(key string) (string, error) {
	ctx := context.Background()
	code, err := rdb.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil // not found — not an error
	}
	if err != nil {
		return "", fmt.Errorf("failed to peek OTP: %w", err)
	}
	return code, nil
}

// Verify checks if the submitted code matches the OTP stored under key.
// Returns true + deletes the key on match (one-time use).
// Returns false (no error) on mismatch.
// Returns an error if the OTP expired, Redis is unavailable, or the
// attempt budget for this key is exhausted (only a 4-digit code — without
// a cap, 10,000 guesses inside the 10-minute window is trivial). A
// lockout forces the caller to request a brand new OTP rather than
// continuing to guess the same one.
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
		attempts, incrErr := rdb.Incr(ctx, attemptsKey(key)).Result()
		if incrErr == nil {
			if attempts == 1 {
				rdb.Expire(ctx, attemptsKey(key), otpExpiry)
			}
			if attempts >= maxAttempts {
				rdb.Del(ctx, key, attemptsKey(key))
				return false, fmt.Errorf("too many incorrect attempts — request a new OTP")
			}
		}
		return false, nil // wrong code — caller returns "incorrect OTP"
	}

	rdb.Del(ctx, key, attemptsKey(key)) // one-time use
	return true, nil
}
