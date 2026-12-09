package repository

import (
	"context"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UserPermissionRow struct {
	PermissionCode string     `gorm:"column:permission_code"`
	ScopeType      string     `gorm:"column:scope_type"`
	ScopeID        *uuid.UUID `gorm:"column:scope_id"`
}

type RoleRepository interface {
	GetBySlug(ctx context.Context, slug string) (*domain.Role, error)
	GetUserPermissions(ctx context.Context, userID uuid.UUID) ([]UserPermissionRow, error)
}

type roleRepository struct {
	db *gorm.DB
}

func NewRoleRepository(db *gorm.DB) RoleRepository {
	return &roleRepository{db: db}
}

func (r *roleRepository) GetBySlug(ctx context.Context, slug string) (*domain.Role, error) {
	var role domain.Role
	err := r.db.WithContext(ctx).Where("slug = ?", slug).First(&role).Error
	if err != nil {
		return nil, err
	}
	return &role, nil
}

func (r *roleRepository) GetUserPermissions(ctx context.Context, userID uuid.UUID) ([]UserPermissionRow, error) {
	var rows []UserPermissionRow
	err := r.db.WithContext(ctx).
		Table("user_roles ur").
		Select("p.code AS permission_code, ur.scope_type, ur.scope_id").
		Joins("JOIN role_permissions rp ON rp.role_id = ur.role_id").
		Joins("JOIN permissions p ON p.id = rp.permission_id").
		Where("ur.user_id = ? AND ur.deleted_at IS NULL AND p.deleted_at IS NULL", userID).
		Scan(&rows).Error
	return rows, err
}
