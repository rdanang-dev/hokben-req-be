package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	"github.com/art3mis/hokben-req-backend/internal/pkg/password"
	"github.com/art3mis/hokben-req-backend/internal/pkg/sanitize"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type AuthService interface {
	Register(ctx context.Context, req dto.RegisterRequest, meta AuditMeta) (*dto.AuthResponse, error)
	Login(ctx context.Context, req dto.LoginRequest, meta AuditMeta) (*dto.AuthResponse, error)
	RefreshToken(ctx context.Context, refreshToken string) (*dto.AuthResponse, error)
	Logout(ctx context.Context, userID, tenantID uuid.UUID, email, accessJTI string, accessExp time.Time, refreshToken string, meta AuditMeta) error
	Me(ctx context.Context, userID uuid.UUID) (*dto.UserResponse, error)
	ListTenantUsers(ctx context.Context, tenantID uuid.UUID) ([]dto.UserResponse, error)
}

type authService struct {
	userRepo   repository.UserRepository
	roleRepo   repository.RoleRepository
	authz      AuthorizationService
	audit      AuditLogService
	jwtUtil    *jwt.JWTUtil
	rdb        *redis.Client
	bcryptCost int
}

func NewAuthService(
	userRepo repository.UserRepository,
	roleRepo repository.RoleRepository,
	authz AuthorizationService,
	audit AuditLogService,
	jwtUtil *jwt.JWTUtil,
	rdb *redis.Client,
	bcryptCost int,
) AuthService {
	return &authService{
		userRepo:   userRepo,
		roleRepo:   roleRepo,
		authz:      authz,
		audit:      audit,
		jwtUtil:    jwtUtil,
		rdb:        rdb,
		bcryptCost: bcryptCost,
	}
}

func (s *authService) Register(ctx context.Context, req dto.RegisterRequest, meta AuditMeta) (*dto.AuthResponse, error) {
	if sanitize.HasXSSVector(req.FullName) || sanitize.HasXSSVector(req.TenantName) {
		return nil, apperrors.ErrInvalidInput
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if existing, _ := s.userRepo.GetByEmail(ctx, email); existing != nil {
		return nil, apperrors.ErrEmailTaken
	}

	hashed, err := password.Hash(req.Password, s.bcryptCost)
	if err != nil {
		return nil, err
	}

	tenant := &domain.Tenant{
		Name:     sanitize.CleanText(req.TenantName),
		Slug:     slugify(req.TenantName) + "-" + uuid.NewString()[:6],
		IsActive: true,
	}
	if err := s.userRepo.CreateTenant(ctx, tenant); err != nil {
		return nil, fmt.Errorf("create tenant: %w", err)
	}

	user := &domain.User{
		TenantID:     tenant.ID,
		Email:        email,
		PasswordHash: hashed,
		FullName:     sanitize.CleanText(req.FullName),
		IsActive:     true,
	}
	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	adminRole, err := s.roleRepo.GetBySlug(ctx, "tenant_admin")
	if err == nil && adminRole != nil {
		_ = s.userRepo.AssignRole(ctx, &domain.UserRole{
			UserID:    user.ID,
			RoleID:    adminRole.ID,
			ScopeType: "tenant",
			ScopeID:   &tenant.ID,
		})
	}

	loaded, err := s.userRepo.GetByID(ctx, user.ID)
	if err == nil && loaded != nil {
		user = loaded
	}

	if s.audit != nil {
		s.audit.Record(ctx, tenant.ID, &user.ID, &user.Email, "AUTH_REGISTER", "user", &user.ID, meta, map[string]interface{}{
			"tenant_slug": tenant.Slug,
		})
	}

	return s.generateTokens(ctx, user)
}

func (s *authService) Login(ctx context.Context, req dto.LoginRequest, meta AuditMeta) (*dto.AuthResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil || !password.Verify(req.Password, user.PasswordHash) {
		return nil, apperrors.ErrInvalidCredentials
	}
	if !user.IsActive {
		return nil, apperrors.ErrForbidden
	}

	if s.audit != nil {
		s.audit.Record(ctx, user.TenantID, &user.ID, &user.Email, "AUTH_LOGIN", "auth", &user.ID, meta, nil)
	}

	return s.generateTokens(ctx, user)
}

func (s *authService) RefreshToken(ctx context.Context, refreshToken string) (*dto.AuthResponse, error) {
	claims, err := s.jwtUtil.ValidateRefreshToken(refreshToken)
	if err != nil {
		return nil, apperrors.ErrTokenInvalid
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil || userID == uuid.Nil {
		return nil, apperrors.ErrTokenInvalid
	}

	if s.rdb != nil {
		blacklistKey := fmt.Sprintf("blacklist:refresh:%s", jwt.HashToken(refreshToken))
		exists, err := s.rdb.Exists(ctx, blacklistKey).Result()
		if err != nil || exists > 0 {
			return nil, apperrors.ErrTokenRevoked
		}
	}

	if s.authz != nil && claims.IssuedAt != nil {
		changedAt, err := s.authz.AuthorizationChangedAt(ctx)
		if err == nil && !claims.IssuedAt.Time.After(changedAt) {
			return nil, apperrors.ErrTokenRevoked
		}
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil || !user.IsActive {
		return nil, apperrors.ErrUnauthorized
	}

	// Single-use refresh rotation: blacklist the consumed refresh token for its remaining TTL.
	if s.rdb != nil && claims.ExpiresAt != nil {
		ttl := time.Until(claims.ExpiresAt.Time)
		if ttl > 0 {
			_ = s.rdb.Set(ctx, fmt.Sprintf("blacklist:refresh:%s", jwt.HashToken(refreshToken)), "1", ttl).Err()
		}
	}

	return s.generateTokens(ctx, user)
}

func (s *authService) Logout(ctx context.Context, userID, tenantID uuid.UUID, email, accessJTI string, accessExp time.Time, refreshToken string, meta AuditMeta) error {
	if s.rdb != nil {
		if accessJTI != "" {
			if ttl := time.Until(accessExp); ttl > 0 {
				_ = s.rdb.Set(ctx, fmt.Sprintf("blacklist:access:%s", accessJTI), "1", ttl).Err()
			}
		}
		if refreshToken != "" {
			if claims, err := s.jwtUtil.ValidateRefreshToken(refreshToken); err == nil && claims.ExpiresAt != nil {
				if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
					_ = s.rdb.Set(ctx, fmt.Sprintf("blacklist:refresh:%s", jwt.HashToken(refreshToken)), "1", ttl).Err()
				}
			}
		}
	}

	if s.audit != nil && tenantID != uuid.Nil {
		s.audit.Record(ctx, tenantID, &userID, &email, "AUTH_LOGOUT", "auth", &userID, meta, nil)
	}
	return nil
}

func (s *authService) Me(ctx context.Context, userID uuid.UUID) (*dto.UserResponse, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	res := s.toUserResponse(ctx, user)
	return &res, nil
}

func (s *authService) ListTenantUsers(ctx context.Context, tenantID uuid.UUID) ([]dto.UserResponse, error) {
	users, err := s.userRepo.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.UserResponse, len(users))
	for i := range users {
		roleIDs, roles := splitRoles(users[i].Roles)
		out[i] = dto.UserResponse{
			ID:        users[i].ID,
			TenantID:  users[i].TenantID,
			Email:     users[i].Email,
			FullName:  users[i].FullName,
			Roles:     roles,
			RoleIDs:   roleIDs,
			IsActive:  users[i].IsActive,
			CreatedAt: users[i].CreatedAt,
		}
	}
	return out, nil
}

func (s *authService) generateTokens(ctx context.Context, user *domain.User) (*dto.AuthResponse, error) {
	roleIDs, roles := splitRoles(user.Roles)

	accessToken, err := s.jwtUtil.GenerateAccessToken(user.ID, user.TenantID, user.Email, roleIDs, roles)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	refreshToken, err := s.jwtUtil.GenerateRefreshToken(user.ID, user.TenantID)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	return &dto.AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    s.jwtUtil.AccessExpirySeconds(),
		User:         s.toUserResponse(ctx, user),
	}, nil
}

func (s *authService) toUserResponse(ctx context.Context, user *domain.User) dto.UserResponse {
	roleIDs, roles := splitRoles(user.Roles)
	resp := dto.UserResponse{
		ID:        user.ID,
		TenantID:  user.TenantID,
		Email:     user.Email,
		FullName:  user.FullName,
		Roles:     roles,
		RoleIDs:   roleIDs,
		IsActive:  user.IsActive,
		CreatedAt: user.CreatedAt,
	}

	if s.authz != nil {
		if scoped, err := s.authz.GetUserPermissions(ctx, user.ID); err == nil {
			perms := make([]dto.ScopedPermResponse, len(scoped))
			for i, p := range scoped {
				perms[i] = dto.ScopedPermResponse{
					Code:      p.Code,
					ScopeType: p.ScopeType,
					ScopeID:   p.ScopeID,
				}
			}
			resp.Permissions = perms
		}
	}

	return resp
}

// splitRoles deduplicates role IDs and slugs (matching living-setup's compact JWT fix).
func splitRoles(roles []domain.Role) ([]uuid.UUID, []string) {
	seen := make(map[uuid.UUID]struct{}, len(roles))
	roleIDs := make([]uuid.UUID, 0, len(roles))
	slugs := make([]string, 0, len(roles))
	for _, r := range roles {
		if _, exists := seen[r.ID]; exists {
			continue
		}
		seen[r.ID] = struct{}{}
		roleIDs = append(roleIDs, r.ID)
		slugs = append(slugs, r.Slug)
	}
	return roleIDs, slugs
}

func slugify(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return '-'
	}, s)
	s = strings.Trim(s, "-")
	if s == "" {
		return "tenant"
	}
	return s
}
