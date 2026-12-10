package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/handler"
	"github.com/art3mis/hokben-req-backend/internal/middleware"
	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type staticAuthz struct {
	permsByUser map[uuid.UUID][]domain.ScopedPermission
}

func (a *staticAuthz) GetUserPermissions(_ context.Context, userID uuid.UUID) ([]domain.ScopedPermission, error) {
	return a.permsByUser[userID], nil
}

func (a *staticAuthz) AuthorizationChangedAt(_ context.Context) (time.Time, error) {
	return time.Time{}, redis.Nil
}

type memTxRepo struct {
	store map[uuid.UUID]*domain.Transaction
}

func (m *memTxRepo) Create(_ context.Context, tx *domain.Transaction) error {
	m.store[tx.ID] = tx
	return nil
}
func (m *memTxRepo) GetByID(_ context.Context, tenantID, id uuid.UUID, allTenants ...bool) (*domain.Transaction, error) {
	tx, ok := m.store[id]
	if !ok || ((len(allTenants) == 0 || !allTenants[0]) && tx.TenantID != tenantID) {
		return nil, errors.New("not found")
	}
	cp := *tx
	return &cp, nil
}
func (m *memTxRepo) GetByIDForUpdate(ctx context.Context, tenantID, id uuid.UUID, allTenants ...bool) (*domain.Transaction, error) {
	return m.GetByID(ctx, tenantID, id, allTenants...)
}
func (m *memTxRepo) GetSummary(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ bool, _ ...bool) (*dto.TransactionSummaryResponse, error) {
	return &dto.TransactionSummaryResponse{}, nil
}
func (m *memTxRepo) List(_ context.Context, tenantID, userID uuid.UUID, canReadAll bool, _ dto.TransactionListQuery, _ ...bool) ([]domain.Transaction, int64, error) {
	var out []domain.Transaction
	for _, tx := range m.store {
		if tx.TenantID != tenantID {
			continue
		}
		if !canReadAll && tx.CreatedBy != userID {
			continue
		}
		out = append(out, *tx)
	}
	return out, int64(len(out)), nil
}
func (m *memTxRepo) Update(_ context.Context, tx *domain.Transaction) error {
	m.store[tx.ID] = tx
	return nil
}
func (m *memTxRepo) SoftDelete(_ context.Context, tenantID, id uuid.UUID) error {
	if tx, ok := m.store[id]; ok && tx.TenantID == tenantID {
		delete(m.store, id)
	}
	return nil
}
func (m *memTxRepo) CreateApprovalAction(_ context.Context, _ *domain.ApprovalAction) error {
	return nil
}
func (m *memTxRepo) ListApprovalActions(_ context.Context, _, _ uuid.UUID) ([]domain.ApprovalAction, error) {
	return nil, nil
}
func (m *memTxRepo) GetTenantNames(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]string, error) {
	return map[uuid.UUID]string{}, nil
}
func (m *memTxRepo) ListTenants(_ context.Context, _ string, _, _ int) ([]domain.Tenant, int64, error) {
	return nil, 0, nil
}
func (m *memTxRepo) RunInTx(_ context.Context, fn func(repository.TransactionRepository, repository.AuditLogRepository) error) error {
	return fn(m, &memAuditRepo{})
}

type memAuditRepo struct{}

func (m *memAuditRepo) Create(_ context.Context, _ *domain.AuditLog) error { return nil }
func (m *memAuditRepo) List(_ context.Context, _ uuid.UUID, _ dto.AuditLogListQuery) ([]domain.AuditLog, int64, error) {
	return nil, 0, nil
}
func (m *memAuditRepo) GetSummary(_ context.Context, _ uuid.UUID) (*dto.AuditLogSummaryResponse, error) {
	return &dto.AuditLogSummaryResponse{}, nil
}
func (m *memAuditRepo) GetByID(_ context.Context, _, _ uuid.UUID) (*domain.AuditLog, error) {
	return nil, errors.New("not found")
}

func TestSecurity_RedisRateLimitAndTokenRevocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	jwtUtil := jwt.New(config.JWTConfig{
		Secret:        "integration-test-secret-32-bytes-long",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 7 * 24 * time.Hour,
	})

	tenantA := uuid.New()
	userA := uuid.New()
	authz := &staticAuthz{
		permsByUser: map[uuid.UUID][]domain.ScopedPermission{
			userA: {{Code: "transaction.read", ScopeType: "tenant", ScopeID: &tenantA}},
		},
	}

	r := gin.New()
	r.POST("/login",
		middleware.RedisRateLimitMiddleware(rdb, "login", 3, time.Minute, nil),
		func(c *gin.Context) { c.Status(http.StatusOK) },
	)
	r.GET("/protected",
		middleware.AuthMiddleware(jwtUtil, rdb, authz),
		middleware.RequirePermission(authz, "transaction.read"),
		func(c *gin.Context) { c.Status(http.StatusOK) },
	)

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{}`))
		req.RemoteAddr = "10.0.0.5:1234"
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}
	w429 := httptest.NewRecorder()
	req429 := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{}`))
	req429.RemoteAddr = "10.0.0.5:1234"
	r.ServeHTTP(w429, req429)
	assert.Equal(t, http.StatusTooManyRequests, w429.Code)
	assert.NotEmpty(t, w429.Header().Get("Retry-After"))

	tok, err := jwtUtil.GenerateAccessToken(userA, tenantA, "staff@hokben.local", nil, []string{"staff"})
	require.NoError(t, err)
	claims, err := jwtUtil.ValidateAccessToken(tok)
	require.NoError(t, err)

	wOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodGet, "/protected", nil)
	reqOK.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(wOK, reqOK)
	assert.Equal(t, http.StatusOK, wOK.Code)

	require.NoError(t, rdb.Set(context.Background(), "blacklist:access:"+claims.ID, "1", 5*time.Minute).Err())
	wRevoked := httptest.NewRecorder()
	reqRevoked := httptest.NewRequest(http.MethodGet, "/protected", nil)
	reqRevoked.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(wRevoked, reqRevoked)
	assert.Equal(t, http.StatusUnauthorized, wRevoked.Code)
}

func TestSecurity_HTTPNegativeBOLAAndInjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtUtil := jwt.New(config.JWTConfig{
		Secret:        "integration-test-secret-32-bytes-long",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 7 * 24 * time.Hour,
	})

	tenantA := uuid.New()
	tenantB := uuid.New()
	staffA1 := uuid.New()
	staffA2 := uuid.New()
	adminB := uuid.New()

	txID := uuid.New()
	repo := &memTxRepo{
		store: map[uuid.UUID]*domain.Transaction{
			txID: {
				ID:          txID,
				TenantID:    tenantA,
				CreatedBy:   staffA1,
				ReferenceNo: "TRX-1",
				Title:       "Confidential Item",
				Category:    "procurement",
				Amount:      10000,
				Currency:    "IDR",
				Status:      domain.TxStatusDraft,
			},
		},
	}

	authz := &staticAuthz{
		permsByUser: map[uuid.UUID][]domain.ScopedPermission{
			staffA1: {
				{Code: "transaction.read", ScopeType: "tenant", ScopeID: &tenantA},
				{Code: "transaction.create", ScopeType: "tenant", ScopeID: &tenantA},
			},
			staffA2: {
				{Code: "transaction.read", ScopeType: "tenant", ScopeID: &tenantA},
			},
			adminB: {
				{Code: "transaction.read", ScopeType: "tenant", ScopeID: &tenantB},
				{Code: "transaction.read_all", ScopeType: "tenant", ScopeID: &tenantB},
			},
		},
	}

	txSvc := service.NewTransactionService(repo, nil, nil)
	txH := handler.NewTransactionHandler(txSvc)

	r := gin.New()
	api := r.Group("/api/v1")
	api.Use(middleware.AuthMiddleware(jwtUtil, nil, authz))
	{
		api.GET("/transactions", middleware.RequirePermission(authz, "transaction.read"), txH.List)
		api.GET("/transactions/:id", middleware.RequirePermission(authz, "transaction.read"), txH.GetByID)
		api.POST("/transactions", middleware.RequirePermission(authz, "transaction.create"), txH.Create)
	}

	tokA1, _ := jwtUtil.GenerateAccessToken(staffA1, tenantA, "s1@a.com", nil, []string{"staff"})
	tokA2, _ := jwtUtil.GenerateAccessToken(staffA2, tenantA, "s2@a.com", nil, []string{"staff"})
	tokB, _ := jwtUtil.GenerateAccessToken(adminB, tenantB, "b@b.com", nil, []string{"tenant_admin"})

	// 1. SQLi attempt in sort_by query parameter -> 400 Bad Request
	wSQLi := httptest.NewRecorder()
	reqSQLi := httptest.NewRequest(http.MethodGet, "/api/v1/transactions?sort_by=amount%3BDROP%20TABLE%20users", nil)
	reqSQLi.Header.Set("Authorization", "Bearer "+tokA1)
	r.ServeHTTP(wSQLi, reqSQLi)
	assert.Equal(t, http.StatusBadRequest, wSQLi.Code)

	// 2. XSS payload on POST /transactions -> 400 Bad Request
	wXSS := httptest.NewRecorder()
	reqXSS := httptest.NewRequest(http.MethodPost, "/api/v1/transactions", bytes.NewBufferString(`{
		"reference_no":"TRX-XSS-1",
		"title":"<script>alert(1)</script>",
		"category":"procurement",
		"amount":5000
	}`))
	reqXSS.Header.Set("Content-Type", "application/json")
	reqXSS.Header.Set("Authorization", "Bearer "+tokA1)
	r.ServeHTTP(wXSS, reqXSS)
	assert.Equal(t, http.StatusBadRequest, wXSS.Code)

	// 3. Same-tenant cross-user BOLA -> 403 Forbidden
	wBOLAUser := httptest.NewRecorder()
	reqBOLAUser := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+txID.String(), nil)
	reqBOLAUser.Header.Set("Authorization", "Bearer "+tokA2)
	r.ServeHTTP(wBOLAUser, reqBOLAUser)
	assert.Equal(t, http.StatusForbidden, wBOLAUser.Code)

	// 4. Cross-tenant BOLA -> 404 Not Found (zero data leaked)
	wBOLATenant := httptest.NewRecorder()
	reqBOLATenant := httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+txID.String(), nil)
	reqBOLATenant.Header.Set("Authorization", "Bearer "+tokB)
	r.ServeHTTP(wBOLATenant, reqBOLATenant)
	assert.Equal(t, http.StatusNotFound, wBOLATenant.Code)
}

func TestSecurity_EnvelopeValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := handler.NewHealthHandler(nil, nil)
	r := gin.New()
	r.GET("/health", h.Check)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, true, body["success"])
	assert.Equal(t, float64(200), body["status_code"])
}
