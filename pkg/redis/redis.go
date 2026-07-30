// Package redis provides the shared Redis client used for cross-instance
// coordination — WS Pub/Sub fan-out (internal/websocket) and directed-offer
// state (internal/service). Kept separate from pkg/otp's own client since
// that one is scoped to OTP storage only; no need to couple the two.
package redis

import (
	"os"
	"strings"

	"github.com/redis/go-redis/v9"
)

var Client *redis.Client

func init() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	
	if strings.HasPrefix(addr, "redis://") || strings.HasPrefix(addr, "rediss://") {
		opt, err := redis.ParseURL(addr)
		if err != nil {
			panic("Invalid REDIS_ADDR url: " + err.Error())
		}
		Client = redis.NewClient(opt)
	} else {
		Client = redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       0,
		})
	}
}
