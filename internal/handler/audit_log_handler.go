package handler

import (
	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AuditLogHandler struct {
	auditService service.AuditLogService
}

func NewAuditLogHandler(auditService service.AuditLogService) *AuditLogHandler {
	return &AuditLogHandler{auditService: auditService}
}

func (h *AuditLogHandler) List(c *gin.Context) {
	var q dto.AuditLogListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 {
		q.PerPage = 20
	}

	tenantID, _ := c.Get("tenantID")
	items, total, err := h.auditService.List(c.Request.Context(), tenantID.(uuid.UUID), q)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.WithPagination(c, items, q.Page, q.PerPage, total)
}

func (h *AuditLogHandler) Summary(c *gin.Context) {
	tenantID, _ := c.Get("tenantID")
	summary, err := h.auditService.GetSummary(c.Request.Context(), tenantID.(uuid.UUID))
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, summary)
}

func (h *AuditLogHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid audit log id")
		return
	}
	tenantID, _ := c.Get("tenantID")
	item, err := h.auditService.GetByID(c.Request.Context(), tenantID.(uuid.UUID), id)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}
