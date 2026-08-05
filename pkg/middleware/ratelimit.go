package middleware

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	sharedredis "instant_delivery_go/pkg/redis"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

// RateLimitByIP returns a Gin middleware allowing at most `limit` requests
// per `window` per client IP, scoped under `bucket` (so /login and /signup
// don't share a counter). Redis-backed (INCR+EXPIRE) so the limit holds
// across every instance behind the load balancer, not just whichever one
// happens to receive a given request — an in-memory limiter would let an
// attacker bypass it just by getting routed to a different instance.
//
// Fails open if Redis is unreachable: a rate limiter going down should
// never become an outage for legitimate traffic.
func RateLimitByIP(bucket string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := fmt.Sprintf("ratelimit:%s:%s", bucket, c.ClientIP())
		ctx := context.Background()

		count, err := sharedredis.Client.Incr(ctx, key).Result()
		if err != nil {
			c.Next()
			return
		}
		if count == 1 {
			sharedredis.Client.Expire(ctx, key, window)
		}
		if count > int64(limit) {
			ttl, err := sharedredis.Client.TTL(ctx, key).Result()
			if err != nil || ttl <= 0 {
				ttl = window
			}
			retryAfterSecs := int(math.Ceil(ttl.Seconds()))
			c.Header("Retry-After", strconv.Itoa(retryAfterSecs))
			response.Error(c, http.StatusTooManyRequests,
				fmt.Sprintf("Too many attempts. Please try again in %s.", formatDuration(ttl)),
				nil,
			)
			c.Abort()
			return
		}
		c.Next()
	}
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	mins := int(d.Minutes())
	secs := int(d.Seconds()) % 60
	if mins > 0 && secs > 0 {
		return fmt.Sprintf("%d minute(s) %d second(s)", mins, secs)
	}
	if mins > 0 {
		return fmt.Sprintf("%d minute(s)", mins)
	}
	return fmt.Sprintf("%d second(s)", secs)
}
