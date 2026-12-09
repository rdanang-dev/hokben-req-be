package dto

import (
	"time"

	"github.com/google/uuid"
)

type RegisterRequest struct {
	Email      string `json:"email" binding:"required,email,max=255"`
	Password   string `json:"password" binding:"required,min=8,max=72"`
	FullName   string `json:"full_name" binding:"required,min=2,max=150"`
	TenantName string `json:"tenant_name" binding:"required,min=2,max=150"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email,max=255"`
	Password string `json:"password" binding:"required,min=1,max=72"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// ScopedPermResponse uses compact JSON keys (c, s, sid) matching living-setup.
type ScopedPermResponse struct {
	Code      string     `json:"c"`
	ScopeType string     `json:"s"`
	ScopeID   *uuid.UUID `json:"sid,omitempty"`
}

type UserResponse struct {
	ID          uuid.UUID            `json:"id"`
	TenantID    uuid.UUID            `json:"tenant_id"`
	Email       string               `json:"email"`
	FullName    string               `json:"full_name"`
	Roles       []string             `json:"roles,omitempty"`
	RoleIDs     []uuid.UUID          `json:"role_ids,omitempty"`
	IsActive    bool                 `json:"is_active"`
	Permissions []ScopedPermResponse `json:"permissions,omitempty"`
	CreatedAt   time.Time            `json:"created_at"`
}

type AuthResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresIn    int64        `json:"expires_in"`
	User         UserResponse `json:"user"`
}
