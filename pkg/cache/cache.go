package cache

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	sharedredis "instant_delivery_go/pkg/redis"
)

// Get fetches a cached value and JSON-unmarshals it into T.
// Returns (nil, false) on miss or error — callers fall back to DB.
func Get[T any](key string) (*T, bool) {
	val, err := sharedredis.Client.Get(context.Background(), key).Result()
	if err != nil {
		log.Printf("[CACHE MISS] %s", key)
		return nil, false
	}
	var out T
	if err := json.Unmarshal([]byte(val), &out); err != nil {
		log.Printf("[CACHE MISS] %s (unmarshal error: %v)", key, err)
		return nil, false
	}
	log.Printf("[CACHE HIT]  %s", key)
	return &out, true
}

// Set marshals value to JSON and stores it with the given TTL.
// Errors are silently swallowed — a cache write failure must never break a request.
func Set(key string, value any, ttl time.Duration) {
	b, err := json.Marshal(value)
	if err != nil {
		return
	}
	sharedredis.Client.Set(context.Background(), key, b, ttl)
	log.Printf("[CACHE SET]  %s (ttl=%s)", key, ttl)
}

// Delete removes one or more keys. Safe to call even if keys don't exist.
func Delete(keys ...string) {
	if len(keys) == 0 {
		return
	}
	sharedredis.Client.Del(context.Background(), keys...)
	log.Printf("[CACHE DEL]  %s", strings.Join(keys, ", "))
}
