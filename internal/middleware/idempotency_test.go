package middleware_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/art3mis/hokben-req-backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdempotencyMiddleware_ReplayAndPayloadConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	tenantID := uuid.New()
	userID := uuid.New()
	var execCount atomic.Int32

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("tenantID", tenantID)
		c.Set("userID", userID)
		c.Next()
	})
	r.POST("/transactions", middleware.IdempotencyMiddleware(rdb, time.Hour), func(c *gin.Context) {
		n := execCount.Add(1)
		c.JSON(http.StatusCreated, gin.H{"call": n})
	})

	// 1. First request executes handler once
	req1 := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewBufferString(`{"amount":1000}`))
	req1.Header.Set("Idempotency-Key", "idem-key-001")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusCreated, w1.Code)
	assert.Empty(t, w1.Header().Get("X-Idempotency-Replayed"))
	assert.Equal(t, int32(1), execCount.Load())

	// 2. Duplicate retry with same key & payload replays response WITHOUT re-executing handler
	req2 := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewBufferString(`{"amount":1000}`))
	req2.Header.Set("Idempotency-Key", "idem-key-001")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusCreated, w2.Code)
	assert.Equal(t, "true", w2.Header().Get("X-Idempotency-Replayed"))
	assert.Equal(t, int32(1), execCount.Load())

	var body2 map[string]interface{}
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &body2))
	assert.Equal(t, float64(1), body2["call"])

	// 3. Same key with DIFFERENT payload returns 409 Conflict
	req3 := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewBufferString(`{"amount":9999}`))
	req3.Header.Set("Idempotency-Key", "idem-key-001")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	assert.Equal(t, http.StatusConflict, w3.Code)
	assert.Equal(t, int32(1), execCount.Load())
}
