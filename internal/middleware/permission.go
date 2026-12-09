package middleware

import (
	"context"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PermissionLookup interface {
	GetUserPermissions(ctx context.Context, userID uuid.UUID) ([]domain.ScopedPermission, error)
}

func RequirePermission(authz PermissionLookup, permissionCode string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userIDVal, exists := c.Get("userID")
		if !exists {
			response.Unauthorized(c, "Authentication required")
			c.Abort()
			return
		}
		tenantIDVal, tExists := c.Get("tenantID")
		if !tExists {
			response.Unauthorized(c, "Tenant context required")
			c.Abort()
			return
		}

		userID := userIDVal.(uuid.UUID)
		tenantID := tenantIDVal.(uuid.UUID)

		perms, err := authz.GetUserPermissions(c.Request.Context(), userID)
		if err != nil {
			response.Forbidden(c, "Unable to verify permissions")
			c.Abort()
			return
		}

		hasPerm := false
		canReadAll := false
		for _, p := range perms {
			if !scopeMatches(p, tenantID) {
				continue
			}
			if p.Code == "transaction.read_all" || p.Code == "*.all" {
				canReadAll = true
			}
			if p.Code == permissionCode || p.Code == "*.all" {
				hasPerm = true
			}
		}

		if !hasPerm {
			response.Forbidden(c, "Insufficient permissions")
			c.Abort()
			return
		}

		c.Set("canReadAll", canReadAll)
		c.Next()
	}
}

func scopeMatches(p domain.ScopedPermission, tenantID uuid.UUID) bool {
	if p.ScopeType == "global" {
		return true
	}
	if p.ScopeType == "tenant" && p.ScopeID != nil && *p.ScopeID == tenantID {
		return true
	}
	return false
}
