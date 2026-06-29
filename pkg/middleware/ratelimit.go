package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"instant_delivery_go/pkg/response"
	sharedredis "instant_delivery_go/pkg/redis"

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
			response.Error(c, http.StatusTooManyRequests, "Too many requests — please wait and try again later", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
