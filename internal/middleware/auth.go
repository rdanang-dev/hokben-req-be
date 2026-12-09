package middleware

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/pkg/jwt"
	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type AuthzVersionChecker interface {
	AuthorizationChangedAt(ctx context.Context) (time.Time, error)
}

type contextKey string

const (
	CtxUserID   contextKey = "userID"
	CtxTenantID contextKey = "tenantID"
	CtxEmail    contextKey = "email"
)

func AuthMiddleware(jwtUtil *jwt.JWTUtil, rdb *redis.Client, authz ...AuthzVersionChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			if token, err := c.Cookie("access_token"); err == nil && token != "" {
				authHeader = "Bearer " + token
			}
		}
		if authHeader == "" {
			response.Unauthorized(c, "Missing authorization header")
			c.Abort()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") || strings.TrimSpace(parts[1]) == "" {
			response.Unauthorized(c, "Invalid authorization header format")
			c.Abort()
			return
		}

		claims, err := jwtUtil.ValidateAccessToken(parts[1])
		if err != nil {
			response.Unauthorized(c, "Invalid or expired token")
			c.Abort()
			return
		}

		// Reserved Zero UUID guard (from living-setup AGENTS.md)
		if claims.UserID == uuid.Nil || claims.TenantID == uuid.Nil {
			response.Unauthorized(c, "Invalid token subject")
			c.Abort()
			return
		}

		// Check Redis access-token revocation blacklist (on logout)
		if rdb != nil && claims.ID != "" {
			revoked, err := rdb.Exists(c.Request.Context(), fmt.Sprintf("blacklist:access:%s", claims.ID)).Result()
			if err == nil && revoked > 0 {
				response.Unauthorized(c, "Token has been revoked")
				c.Abort()
				return
			}
		}

		// Check global authorization kill stamp (authz:changed_at)
		if len(authz) > 0 && authz[0] != nil && claims.IssuedAt != nil {
			changedAt, err := authz[0].AuthorizationChangedAt(c.Request.Context())
			if err == nil && !claims.IssuedAt.Time.After(changedAt) {
				response.Unauthorized(c, "Token invalidated")
				c.Abort()
				return
			}
		}

		c.Set("userID", claims.UserID)
		c.Set("tenantID", claims.TenantID)
		c.Set("email", claims.Email)
		c.Set("roleIDs", claims.RoleIDs)
		c.Set("roles", claims.Roles)
		c.Set("tokenJTI", claims.ID)
		if claims.ExpiresAt != nil {
			c.Set("tokenExp", claims.ExpiresAt.Time)
		}

		reqCtx := context.WithValue(c.Request.Context(), CtxUserID, claims.UserID)
		reqCtx = context.WithValue(reqCtx, CtxTenantID, claims.TenantID)
		reqCtx = context.WithValue(reqCtx, CtxEmail, claims.Email)
		c.Request = c.Request.WithContext(reqCtx)

		c.Next()
	}
}
