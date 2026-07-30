// Package redis provides the shared Redis client used for cross-instance
// coordination — WS Pub/Sub fan-out (internal/websocket) and directed-offer
// state (internal/service). Kept separate from pkg/otp's own client since
// that one is scoped to OTP storage only; no need to couple the two.
package redis

import (
	"os"

	"github.com/redis/go-redis/v9"
)

var Client *redis.Client

func init() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	
	if len(addr) > 8 && (addr[:8] == "redis://" || addr[:9] == "rediss://") {
		opt, _ := redis.ParseURL(addr)
		Client = redis.NewClient(opt)
	} else {
		Client = redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       0,
		})
	}
}
