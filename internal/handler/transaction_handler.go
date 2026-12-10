package handler

import (
	"net/http"

	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/pkg/response"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type TransactionHandler struct {
	txService service.TransactionService
}

func NewTransactionHandler(txService service.TransactionService) *TransactionHandler {
	return &TransactionHandler{txService: txService}
}

func (h *TransactionHandler) List(c *gin.Context) {
	var q dto.TransactionListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 {
		q.PerPage = 10
	}

	items, total, err := h.txService.List(c.Request.Context(), actorFromContext(c), q)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.WithPagination(c, items, q.Page, q.PerPage, total)
}

func (h *TransactionHandler) ListTenants(c *gin.Context) {
	var q struct {
		Search  string `form:"search"`
		Page    int    `form:"page"`
		PerPage int    `form:"per_page"`
	}
	_ = c.ShouldBindQuery(&q)
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 {
		q.PerPage = 10
	}
	tenants, total, err := h.txService.ListTenants(c.Request.Context(), q.Search, q.Page, q.PerPage)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.WithPagination(c, tenants, q.Page, q.PerPage, total)
}

func (h *TransactionHandler) Summary(c *gin.Context) {
	summary, err := h.txService.GetSummary(c.Request.Context(), actorFromContext(c), c.Query("tenant_id"))
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, summary)
}

func (h *TransactionHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	item, err := h.txService.GetByID(c.Request.Context(), actorFromContext(c), id)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *TransactionHandler) Create(c *gin.Context) {
	var req dto.CreateTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	item, err := h.txService.Create(c.Request.Context(), actorFromContext(c), req)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.Created(c, item)
}

func (h *TransactionHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	var req dto.UpdateTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	item, err := h.txService.Update(c.Request.Context(), actorFromContext(c), id, req)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *TransactionHandler) Submit(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	item, err := h.txService.Submit(c.Request.Context(), actorFromContext(c), id)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *TransactionHandler) Approve(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	item, err := h.txService.Approve(c.Request.Context(), actorFromContext(c), id)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *TransactionHandler) Reject(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	var req dto.RejectTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	item, err := h.txService.Reject(c.Request.Context(), actorFromContext(c), id, req)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *TransactionHandler) Cancel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	item, err := h.txService.Cancel(c.Request.Context(), actorFromContext(c), id)
	if err != nil {
		response.MapError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *TransactionHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid transaction id")
		return
	}
	if err := h.txService.Delete(c.Request.Context(), actorFromContext(c), id); err != nil {
		response.MapError(c, err)
		return
	}
	response.WithMessage(c, http.StatusOK, "Transaction deleted")
}

func actorFromContext(c *gin.Context) service.ActorContext {
	userID, _ := c.Get("userID")
	tenantID, _ := c.Get("tenantID")
	email, _ := c.Get("email")
	canReadAll, _ := c.Get("canReadAll")
	rolesVal, _ := c.Get("roles")
	roles, _ := rolesVal.([]string)
	readAll, _ := canReadAll.(bool)
	return service.ActorContext{
		UserID:     userID.(uuid.UUID),
		TenantID:   tenantID.(uuid.UUID),
		Email:      stringVal(email),
		CanReadAll: readAll,
		Roles:      roles,
		Meta:       extractMeta(c),
	}
}
