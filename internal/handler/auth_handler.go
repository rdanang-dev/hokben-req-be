package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AuthHandler struct {
	authService service.AuthService
	authz       service.AuthorizationService
}

func NewAuthHandler(authService service.AuthService, authz service.AuthorizationService) *AuthHandler {
	return &AuthHandler{authService: authService, authz: authz}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	res, err := h.authService.Register(c.Request.Context(), req, extractMeta(c))
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.Created(c, res)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	res, err := h.authService.Login(c.Request.Context(), req, extractMeta(c))
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req dto.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	res, err := h.authService.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = c.ShouldBindJSON(&body)

	userID, _ := c.Get("userID")
	tenantID, _ := c.Get("tenantID")
	email, _ := c.Get("email")
	jti, _ := c.Get("tokenJTI")
	expVal, ok := c.Get("tokenExp")
	var exp time.Time
	if ok {
		exp, _ = expVal.(time.Time)
	}

	_ = h.authService.Logout(
		c.Request.Context(),
		userID.(uuid.UUID),
		tenantID.(uuid.UUID),
		email.(string),
		stringVal(jti),
		exp,
		strings.TrimSpace(body.RefreshToken),
		extractMeta(c),
	)
	response.WithMessage(c, http.StatusOK, "Logged out successfully")
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, _ := c.Get("userID")
	res, err := h.authService.Me(c.Request.Context(), userID.(uuid.UUID))
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, res)
}

func (h *AuthHandler) ListUsers(c *gin.Context) {
	tenantID, _ := c.Get("tenantID")
	users, err := h.authService.ListTenantUsers(c.Request.Context(), tenantID.(uuid.UUID))
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, users)
}

func (h *AuthHandler) FlushAuthz(c *gin.Context) {
	if h.authz != nil {
		_ = h.authz.FlushAllPermissions(c.Request.Context())
		_ = h.authz.TouchAuthorizationVersion(c.Request.Context())
	}
	response.WithMessage(c, http.StatusOK, "Authorization cache flushed")
}

func extractMeta(c *gin.Context) service.AuditMeta {
	return service.AuditMeta{
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	}
}

func stringVal(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
