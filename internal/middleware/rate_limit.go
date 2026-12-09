package middleware

import (
	"fmt"
	"strconv"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// redisRateLimitScript atomically increments a fixed-window counter and sets TTL on first hit.
var redisRateLimitScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
    redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
local ttl = redis.call("PTTL", KEYS[1])
return {current, ttl}
`)

// RedisRateLimitMiddleware enforces distributed per-key rate limiting backed by Redis.
func RedisRateLimitMiddleware(rdb *redis.Client, bucket string, limit int, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	if keyFn == nil {
		keyFn = func(c *gin.Context) string { return c.ClientIP() }
	}
	windowMs := window.Milliseconds()
	if windowMs <= 0 {
		windowMs = 60_000
	}

	return func(c *gin.Context) {
		if rdb == nil || limit <= 0 {
			c.Next()
			return
		}

		identifier := keyFn(c)
		key := fmt.Sprintf("rl:%s:%s", bucket, identifier)

		res, err := redisRateLimitScript.Run(c.Request.Context(), rdb, []string{key}, windowMs).Int64Slice()
		if err != nil || len(res) < 2 {
			// If Redis is unavailable, fail open with header notice rather than breaking all traffic.
			c.Next()
			return
		}

		count := res[0]
		ttlMs := res[1]
		if ttlMs < 0 {
			ttlMs = windowMs
		}

		remaining := int64(limit) - count
		if remaining < 0 {
			remaining = 0
		}

		c.Header("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Header("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))

		if count > int64(limit) {
			retryAfterSec := (ttlMs + 999) / 1000
			c.Header("Retry-After", strconv.FormatInt(retryAfterSec, 10))
			response.TooManyRequests(c, "Rate limit exceeded. Please try again later.")
			c.Abort()
			return
		}

		c.Next()
	}
}
