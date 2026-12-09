package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	authzCachePrefix = "authz:user:"
	authzVersionKey  = "authz:changed_at"
	authzCacheTTL    = 10 * time.Minute
)

type AuthorizationService interface {
	GetUserPermissions(ctx context.Context, userID uuid.UUID) ([]domain.ScopedPermission, error)
	InvalidateUserPermissions(ctx context.Context, userID uuid.UUID) error
	FlushAllPermissions(ctx context.Context) error
	TouchAuthorizationVersion(ctx context.Context) error
	AuthorizationChangedAt(ctx context.Context) (time.Time, error)
}

type authorizationService struct {
	roleRepo repository.RoleRepository
	rdb      *redis.Client
}

func NewAuthorizationService(roleRepo repository.RoleRepository, rdb *redis.Client) AuthorizationService {
	return &authorizationService{roleRepo: roleRepo, rdb: rdb}
}

func (s *authorizationService) TouchAuthorizationVersion(ctx context.Context) error {
	if s.rdb == nil {
		return nil
	}
	return s.rdb.Set(ctx, authzVersionKey, time.Now().UTC().UnixNano(), 0).Err()
}

func (s *authorizationService) AuthorizationChangedAt(ctx context.Context) (time.Time, error) {
	if s.rdb == nil {
		return time.Time{}, redis.Nil
	}
	val, err := s.rdb.Get(ctx, authzVersionKey).Int64()
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, val), nil
}

func (s *authorizationService) GetUserPermissions(ctx context.Context, userID uuid.UUID) ([]domain.ScopedPermission, error) {
	key := authzCachePrefix + userID.String()

	if s.rdb != nil {
		if cached, err := s.rdb.Get(ctx, key).Result(); err == nil && cached != "" {
			var perms []domain.ScopedPermission
			if json.Unmarshal([]byte(cached), &perms) == nil {
				return perms, nil
			}
		}
	}

	raw, err := s.roleRepo.GetUserPermissions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load permissions: %w", err)
	}

	perms := make([]domain.ScopedPermission, len(raw))
	for i, r := range raw {
		perms[i] = domain.ScopedPermission{
			Code:      r.PermissionCode,
			ScopeType: r.ScopeType,
			ScopeID:   r.ScopeID,
		}
	}

	if s.rdb != nil {
		if data, err := json.Marshal(perms); err == nil {
			_ = s.rdb.Set(ctx, key, data, authzCacheTTL).Err()
		}
	}

	return perms, nil
}

func (s *authorizationService) InvalidateUserPermissions(ctx context.Context, userID uuid.UUID) error {
	if s.rdb == nil {
		return nil
	}
	return s.rdb.Del(ctx, authzCachePrefix+userID.String()).Err()
}

func (s *authorizationService) FlushAllPermissions(ctx context.Context) error {
	if s.rdb == nil {
		return nil
	}
	var cursor uint64
	for {
		keys, next, err := s.rdb.Scan(ctx, cursor, authzCachePrefix+"*", 100).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return nil
}
