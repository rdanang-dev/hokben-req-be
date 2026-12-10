package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/art3mis/hokben-req-backend/internal/config"
	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	"github.com/art3mis/hokben-req-backend/internal/pkg/password"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeUserRepo struct {
	users map[uuid.UUID]*domain.User
}

func (r *fakeUserRepo) Create(_ context.Context, u *domain.User) error {
	r.users[u.ID] = u
	return nil
}
func (r *fakeUserRepo) CreateTenant(_ context.Context, _ *domain.Tenant) error { return nil }
func (r *fakeUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	for _, u := range r.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, errors.New("not found")
}
func (r *fakeUserRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	u, ok := r.users[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return u, nil
}
func (r *fakeUserRepo) GetByIDs(_ context.Context, _ uuid.UUID, _ []uuid.UUID) (map[uuid.UUID]domain.User, error) {
	return nil, nil
}
func (r *fakeUserRepo) ListByTenant(_ context.Context, _ uuid.UUID) ([]domain.User, error) {
	return nil, nil
}
func (r *fakeUserRepo) AssignRole(_ context.Context, _ *domain.UserRole) error { return nil }

type fakeRoleRepo struct {
	rows []repository.UserPermissionRow
}

func (r *fakeRoleRepo) GetBySlug(_ context.Context, _ string) (*domain.Role, error) {
	return nil, errors.New("not found")
}
func (r *fakeRoleRepo) GetUserPermissions(_ context.Context, _ uuid.UUID) ([]repository.UserPermissionRow, error) {
	return r.rows, nil
}

func TestAuthService_CompactJWTAndRefreshRotation(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	hash, err := password.Hash("Secret#123", 4)
	require.NoError(t, err)

	tenantID := uuid.New()
	userID := uuid.New()
	roleID := uuid.New()

	userRepo := &fakeUserRepo{
		users: map[uuid.UUID]*domain.User{
			userID: {
				ID:           userID,
				TenantID:     tenantID,
				Email:        "staff@hokben.local",
				PasswordHash: hash,
				FullName:     "Andi",
				IsActive:     true,
				// Duplicate role rows like living-setup's splitRoles test case
				Roles: []domain.Role{
					{ID: roleID, Slug: "staff"},
					{ID: roleID, Slug: "staff"},
				},
			},
		},
	}
	roleRepo := &fakeRoleRepo{
		rows: []repository.UserPermissionRow{
			{PermissionCode: "transaction.read", ScopeType: "tenant", ScopeID: &tenantID},
		},
	}

	jwtUtil := jwt.New(config.JWTConfig{
		Secret:        "auth-service-test-secret-32-bytes-key",
		AccessExpiry:  15 * time.Minute,
		RefreshExpiry: 24 * time.Hour,
	})
	authz := service.NewAuthorizationService(roleRepo, rdb)
	authSvc := service.NewAuthService(userRepo, roleRepo, authz, nil, jwtUtil, rdb, 4)

	// Bad password -> ErrInvalidCredentials
	_, err = authSvc.Login(ctx, dto.LoginRequest{Email: "staff@hokben.local", Password: "wrong"}, service.AuditMeta{})
	assert.ErrorIs(t, err, apperrors.ErrInvalidCredentials)

	// Valid login -> deduped roles in compact JWT + compact permissions in response
	res, err := authSvc.Login(ctx, dto.LoginRequest{Email: "staff@hokben.local", Password: "Secret#123"}, service.AuditMeta{})
	require.NoError(t, err)
	assert.Len(t, res.User.Roles, 1)
	assert.Len(t, res.User.RoleIDs, 1)
	require.Len(t, res.User.Permissions, 1)
	assert.Equal(t, "transaction.read", res.User.Permissions[0].Code)

	// Refresh rotation works once
	refreshed, err := authSvc.RefreshToken(ctx, res.RefreshToken)
	require.NoError(t, err)
	assert.NotEmpty(t, refreshed.AccessToken)

	// Reusing old refresh token must fail (blacklisted in Redis)
	_, err = authSvc.RefreshToken(ctx, res.RefreshToken)
	assert.ErrorIs(t, err, apperrors.ErrTokenRevoked)
}
