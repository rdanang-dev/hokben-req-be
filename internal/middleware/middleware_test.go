package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/middleware"
	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockPermLookup struct {
	perms []domain.ScopedPermission
	err   error
}

func (m mockPermLookup) GetUserPermissions(_ context.Context, _ uuid.UUID) ([]domain.ScopedPermission, error) {
	return m.perms, m.err
}

type mockVersionChecker struct {
	changedAt time.Time
	err       error
}

func (m mockVersionChecker) AuthorizationChangedAt(_ context.Context) (time.Time, error) {
	return m.changedAt, m.err
}

func TestAuthMiddleware_RejectsNilUUIDAndKillStamp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	j := jwt.New(config.JWTConfig{
		Secret:        "super-secret-32-bytes-long-key-1234",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 7 * 24 * time.Hour,
	})

	// 1. Missing header -> 401
	r := gin.New()
	r.Use(middleware.AuthMiddleware(j, nil))
	r.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	// 2. Nil TenantID -> 401
	badTok, err := j.GenerateAccessToken(uuid.New(), uuid.Nil, "a@b.com", nil, nil)
	require.NoError(t, err)
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+badTok)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	// 3. Kill stamp after token IssuedAt -> 401
	r2 := gin.New()
	r2.Use(middleware.AuthMiddleware(j, nil, mockVersionChecker{changedAt: time.Now().Add(time.Minute)}))
	r2.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	goodTok, err := j.GenerateAccessToken(uuid.New(), uuid.New(), "a@b.com", nil, []string{"staff"})
	require.NoError(t, err)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+goodTok)
	r2.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequirePermission_TenantScopeIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenantA := uuid.New()
	tenantB := uuid.New()
	userID := uuid.New()

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", userID)
		c.Set("tenantID", tenantA)
		c.Next()
	})
	r.GET("/tx", middleware.RequirePermission(mockPermLookup{
		perms: []domain.ScopedPermission{
			{Code: "transaction.read", ScopeType: "tenant", ScopeID: &tenantB}, // belongs to Tenant B!
		},
	}, "transaction.read"), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/tx", nil))
	assert.Equal(t, http.StatusForbidden, w.Code, "permission scoped to another tenant must be denied")
}
