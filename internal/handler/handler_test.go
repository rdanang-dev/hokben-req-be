package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/art3mis/hokben-req-backend/docs"
	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/handler"
	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Mocks ---

type mockAuthService struct{}

func (m *mockAuthService) Register(_ context.Context, req dto.RegisterRequest, _ service.AuditMeta) (*dto.AuthResponse, error) {
	return &dto.AuthResponse{
		AccessToken:  "access-tok",
		RefreshToken: "refresh-tok",
		ExpiresIn:    900,
		User:         dto.UserResponse{Email: req.Email, FullName: req.FullName},
	}, nil
}
func (m *mockAuthService) Login(_ context.Context, req dto.LoginRequest, _ service.AuditMeta) (*dto.AuthResponse, error) {
	if req.Password != "Demo1234!" {
		return nil, apperrors.ErrInvalidCredentials
	}
	return &dto.AuthResponse{AccessToken: "access-tok", RefreshToken: "refresh-tok", ExpiresIn: 900}, nil
}
func (m *mockAuthService) RefreshToken(_ context.Context, rt string) (*dto.AuthResponse, error) {
	if rt == "bad" {
		return nil, apperrors.ErrTokenInvalid
	}
	return &dto.AuthResponse{AccessToken: "new-access", RefreshToken: "new-refresh", ExpiresIn: 900}, nil
}
func (m *mockAuthService) Logout(_ context.Context, _, _ uuid.UUID, _, _ string, _ time.Time, _ string, _ service.AuditMeta) error {
	return nil
}
func (m *mockAuthService) Me(_ context.Context, uid uuid.UUID) (*dto.UserResponse, error) {
	return &dto.UserResponse{ID: uid, Email: "admin@hokben.local"}, nil
}
func (m *mockAuthService) ListTenantUsers(_ context.Context, tid uuid.UUID) ([]dto.UserResponse, error) {
	return []dto.UserResponse{{ID: uuid.New(), TenantID: tid, Email: "staff@hokben.local"}}, nil
}

type mockAuthzService struct {
	flushed bool
}

func (m *mockAuthzService) GetUserPermissions(_ context.Context, _ uuid.UUID) ([]domain.ScopedPermission, error) {
	return nil, nil
}
func (m *mockAuthzService) InvalidateUserPermissions(_ context.Context, _ uuid.UUID) error { return nil }
func (m *mockAuthzService) FlushAllPermissions(_ context.Context) error {
	m.flushed = true
	return nil
}
func (m *mockAuthzService) TouchAuthorizationVersion(_ context.Context) error { return nil }
func (m *mockAuthzService) AuthorizationChangedAt(_ context.Context) (time.Time, error) {
	return time.Time{}, nil
}

type mockTxService struct{}

func (m *mockTxService) Create(_ context.Context, actor service.ActorContext, req dto.CreateTransactionRequest) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: uuid.New(), TenantID: actor.TenantID, ReferenceNo: req.ReferenceNo, Status: "draft"}, nil
}
func (m *mockTxService) GetByID(_ context.Context, actor service.ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: id, TenantID: actor.TenantID, Status: "draft"}, nil
}
func (m *mockTxService) List(_ context.Context, actor service.ActorContext, _ dto.TransactionListQuery) ([]dto.TransactionResponse, int64, error) {
	return []dto.TransactionResponse{{ID: uuid.New(), TenantID: actor.TenantID, ReferenceNo: "TRX-1"}}, 1, nil
}
func (m *mockTxService) Update(_ context.Context, actor service.ActorContext, id uuid.UUID, req dto.UpdateTransactionRequest) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: id, TenantID: actor.TenantID, Title: req.Title, Status: "draft"}, nil
}
func (m *mockTxService) Submit(_ context.Context, _ service.ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: id, Status: "pending"}, nil
}
func (m *mockTxService) Approve(_ context.Context, _ service.ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: id, Status: "approved"}, nil
}
func (m *mockTxService) Reject(_ context.Context, _ service.ActorContext, id uuid.UUID, req dto.RejectTransactionRequest) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: id, Status: "rejected", RejectionReason: &req.Reason}, nil
}
func (m *mockTxService) Cancel(_ context.Context, _ service.ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	return &dto.TransactionResponse{ID: id, Status: "cancelled"}, nil
}
func (m *mockTxService) Delete(_ context.Context, _ service.ActorContext, _ uuid.UUID) error {
	return nil
}
func (m *mockTxService) GetSummary(_ context.Context, _ service.ActorContext, _ string) (*dto.TransactionSummaryResponse, error) {
	return &dto.TransactionSummaryResponse{Total: 1, Pending: 0, Approved: 1, Drafts: 0}, nil
}
func (m *mockTxService) ListTenants(_ context.Context, _ string, _, _ int) ([]domain.Tenant, int64, error) {
	return nil, 0, nil
}

type mockAuditService struct{}

func (m *mockAuditService) Record(_ context.Context, _ uuid.UUID, _ *uuid.UUID, _ *string, _, _ string, _ *uuid.UUID, _ service.AuditMeta, _ map[string]interface{}) {
}
func (m *mockAuditService) List(_ context.Context, tid uuid.UUID, _ dto.AuditLogListQuery) ([]dto.AuditLogResponse, int64, error) {
	return []dto.AuditLogResponse{{ID: uuid.New(), TenantID: tid, Action: "TX_CREATE"}}, 1, nil
}
func (m *mockAuditService) GetSummary(_ context.Context, _ uuid.UUID) (*dto.AuditLogSummaryResponse, error) {
	return &dto.AuditLogSummaryResponse{Total: 1, AuthLogin: 1}, nil
}
func (m *mockAuditService) GetByID(_ context.Context, tid, id uuid.UUID) (*dto.AuditLogResponse, error) {
	return &dto.AuditLogResponse{ID: id, TenantID: tid, Action: "TX_CREATE"}, nil
}

func injectActor(uid, tid uuid.UUID) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("userID", uid)
		c.Set("tenantID", tid)
		c.Set("email", "admin@hokben.local")
		c.Set("canReadAll", true)
		c.Set("roles", []string{"tenant_admin"})
		c.Set("tokenJTI", "jti-1")
		c.Set("tokenExp", time.Now().Add(time.Minute))
		c.Next()
	}
}

func TestAllEndpoints_HandlersCoverage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uid := uuid.New()
	tid := uuid.New()
	txID := uuid.New()
	auditID := uuid.New()

	authzMock := &mockAuthzService{}
	authH := handler.NewAuthHandler(&mockAuthService{}, authzMock)
	txH := handler.NewTransactionHandler(&mockTxService{})
	auditH := handler.NewAuditLogHandler(&mockAuditService{})
	healthH := handler.NewHealthHandler(nil, nil)

	r := gin.New()
	r.GET("/health", healthH.Check)
	r.POST("/api/v1/auth/register", authH.Register)
	r.POST("/api/v1/auth/login", authH.Login)
	r.POST("/api/v1/auth/refresh", authH.RefreshToken)

	p := r.Group("/api/v1")
	p.Use(injectActor(uid, tid))
	p.POST("/auth/logout", authH.Logout)
	p.GET("/auth/me", authH.Me)
	p.GET("/users", authH.ListUsers)
	p.POST("/authz/flush", authH.FlushAuthz)

	p.GET("/transactions", txH.List)
	p.GET("/transactions/:id", txH.GetByID)
	p.POST("/transactions", txH.Create)
	p.PUT("/transactions/:id", txH.Update)
	p.POST("/transactions/:id/submit", txH.Submit)
	p.POST("/transactions/:id/approve", txH.Approve)
	p.POST("/transactions/:id/reject", txH.Reject)
	p.POST("/transactions/:id/cancel", txH.Cancel)
	p.DELETE("/transactions/:id", txH.Delete)

	p.GET("/audit-logs", auditH.List)
	p.GET("/audit-logs/:id", auditH.GetByID)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"health", "GET", "/health", "", 200},
		{"register", "POST", "/api/v1/auth/register", `{"email":"new@hokben.local","password":"Password123","full_name":"New User","tenant_name":"HokBen New"}`, 201},
		{"login_ok", "POST", "/api/v1/auth/login", `{"email":"admin@hokben.local","password":"Demo1234!"}`, 200},
		{"login_bad", "POST", "/api/v1/auth/login", `{"email":"admin@hokben.local","password":"wrong"}`, 401},
		{"refresh_ok", "POST", "/api/v1/auth/refresh", `{"refresh_token":"valid-rt"}`, 200},
		{"refresh_bad", "POST", "/api/v1/auth/refresh", `{"refresh_token":"bad"}`, 401},
		{"logout", "POST", "/api/v1/auth/logout", `{"refresh_token":"rt"}`, 200},
		{"me", "GET", "/api/v1/auth/me", "", 200},
		{"users", "GET", "/api/v1/users", "", 200},
		{"authz_flush", "POST", "/api/v1/authz/flush", "", 200},
		{"tx_list", "GET", "/api/v1/transactions?page=1&per_page=10", "", 200},
		{"tx_get", "GET", "/api/v1/transactions/" + txID.String(), "", 200},
		{"tx_get_bad_uuid", "GET", "/api/v1/transactions/not-a-uuid", "", 400},
		{"tx_create", "POST", "/api/v1/transactions", `{"reference_no":"TRX-10","title":"Bento Pack","category":"procurement","amount":12000}`, 201},
		{"tx_update", "PUT", "/api/v1/transactions/" + txID.String(), `{"title":"Updated Bento","category":"procurement","amount":15000}`, 200},
		{"tx_submit", "POST", "/api/v1/transactions/" + txID.String() + "/submit", "", 200},
		{"tx_approve", "POST", "/api/v1/transactions/" + txID.String() + "/approve", "", 200},
		{"tx_reject", "POST", "/api/v1/transactions/" + txID.String() + "/reject", `{"reason":"Invalid attachment"}`, 200},
		{"tx_cancel", "POST", "/api/v1/transactions/" + txID.String() + "/cancel", "", 200},
		{"tx_delete", "DELETE", "/api/v1/transactions/" + txID.String(), "", 200},
		{"audit_list", "GET", "/api/v1/audit-logs?page=1&per_page=20", "", 200},
		{"audit_get", "GET", "/api/v1/audit-logs/" + auditID.String(), "", 200},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			assert.Equal(t, tc.want, w.Code, "body=%s", w.Body.String())

			var env map[string]interface{}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
			assert.Equal(t, tc.want < 400, env["success"])
		})
	}
	assert.True(t, authzMock.flushed)
}

func TestSwaggerYAML_CoversAllAPIEndpoints(t *testing.T) {
	spec := string(docs.SwaggerYAML)
	expectedPaths := []string{
		"/health:",
		"/auth/register:",
		"/auth/login:",
		"/auth/refresh:",
		"/auth/logout:",
		"/auth/me:",
		"/users:",
		"/authz/flush:",
		"/transactions:",
		"/transactions/{id}:",
		"/transactions/{id}/submit:",
		"/transactions/{id}/approve:",
		"/transactions/{id}/reject:",
		"/transactions/{id}/cancel:",
		"/audit-logs:",
		"/audit-logs/{id}:",
	}
	for _, p := range expectedPaths {
		assert.True(t, strings.Contains(spec, p), "swagger.yaml missing path %s", p)
	}
}
