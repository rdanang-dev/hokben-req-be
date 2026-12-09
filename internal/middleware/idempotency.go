package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type idempotencyRecord struct {
	Processing  bool   `json:"processing"`
	RequestHash string `json:"request_hash"`
	Status      int    `json:"status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty"`
}

type bodyCaptureWriter struct {
	gin.ResponseWriter
	buf *bytes.Buffer
}

func (w *bodyCaptureWriter) Write(b []byte) (int, error) {
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyCaptureWriter) WriteString(s string) (int, error) {
	w.buf.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// IdempotencyMiddleware enforces Redis-backed Idempotency-Key replay & conflict checks
// scoped by (tenant_id, user_id, Idempotency-Key).
func IdempotencyMiddleware(rdb *redis.Client, ttl time.Duration) gin.HandlerFunc {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	return func(c *gin.Context) {
		key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if key == "" || rdb == nil {
			c.Next()
			return
		}
		if len(key) > 128 {
			response.BadRequest(c, "Idempotency-Key exceeds 128 characters")
			c.Abort()
			return
		}

		rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
		if err != nil {
			response.BadRequest(c, "Failed to read request body")
			c.Abort()
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(rawBody))

		sum := sha256.Sum256([]byte(c.Request.Method + ":" + c.Request.URL.Path + ":" + string(rawBody)))
		reqHash := hex.EncodeToString(sum[:])

		redisKey := fmt.Sprintf("idem:%s:%s:%s", ctxUUIDString(c, "tenantID"), ctxUUIDString(c, "userID"), key)
		ctx := c.Request.Context()

		lockPayload, _ := json.Marshal(idempotencyRecord{
			Processing:  true,
			RequestHash: reqHash,
		})

		acquired, err := rdb.SetNX(ctx, redisKey, lockPayload, 30*time.Second).Result()
		if err != nil {
			// Fail-open if Redis is temporarily unavailable so writes continue normally.
			c.Next()
			return
		}

		if !acquired {
			existingRaw, getErr := rdb.Get(ctx, redisKey).Bytes()
			if getErr != nil {
				response.WithMessage(c, http.StatusConflict, "Request with this Idempotency-Key is already in progress")
				c.Abort()
				return
			}
			var existing idempotencyRecord
			if jsonErr := json.Unmarshal(existingRaw, &existing); jsonErr != nil {
				response.WithMessage(c, http.StatusConflict, "Request with this Idempotency-Key is already in progress")
				c.Abort()
				return
			}
			if existing.RequestHash != reqHash {
				response.WithMessage(c, http.StatusConflict, "Idempotency-Key reused with different request payload")
				c.Abort()
				return
			}
			if existing.Processing {
				response.WithMessage(c, http.StatusConflict, "Request with this Idempotency-Key is already in progress")
				c.Abort()
				return
			}

			ct := existing.ContentType
			if ct == "" {
				ct = "application/json; charset=utf-8"
			}
			c.Header("X-Idempotency-Replayed", "true")
			c.Data(existing.Status, ct, existing.Body)
			c.Abort()
			return
		}

		writer := &bodyCaptureWriter{
			ResponseWriter: c.Writer,
			buf:            &bytes.Buffer{},
		}
		c.Writer = writer

		c.Next()

		status := c.Writer.Status()
		if c.IsAborted() && status >= 500 || status >= 500 {
			_ = rdb.Del(ctx, redisKey).Err()
			return
		}

		saved, _ := json.Marshal(idempotencyRecord{
			Processing:  false,
			RequestHash: reqHash,
			Status:      status,
			ContentType: c.Writer.Header().Get("Content-Type"),
			Body:        writer.buf.Bytes(),
		})
		_ = rdb.Set(ctx, redisKey, saved, ttl).Err()
	}
}

func ctxUUIDString(c *gin.Context, name string) string {
	val, exists := c.Get(name)
	if !exists {
		return "anon"
	}
	if u, ok := val.(uuid.UUID); ok {
		return u.String()
	}
	return fmt.Sprintf("%v", val)
}
