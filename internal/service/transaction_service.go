package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/art3mis/hokben-req-backend/internal/pkg/sanitize"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type ActorContext struct {
	UserID     uuid.UUID
	TenantID   uuid.UUID
	Email      string
	CanReadAll bool
	Roles      []string
	Meta       AuditMeta
}

type TransactionService interface {
	Create(ctx context.Context, actor ActorContext, req dto.CreateTransactionRequest) (*dto.TransactionResponse, error)
	GetByID(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error)
	GetSummary(ctx context.Context, actor ActorContext, tenantFilter string) (*dto.TransactionSummaryResponse, error)
	List(ctx context.Context, actor ActorContext, q dto.TransactionListQuery) ([]dto.TransactionResponse, int64, error)
	ListTenants(ctx context.Context, search string, page, perPage int) ([]domain.Tenant, int64, error)
	Update(ctx context.Context, actor ActorContext, id uuid.UUID, req dto.UpdateTransactionRequest) (*dto.TransactionResponse, error)
	Submit(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error)
	Approve(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error)
	Reject(ctx context.Context, actor ActorContext, id uuid.UUID, req dto.RejectTransactionRequest) (*dto.TransactionResponse, error)
	Cancel(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error)
	Delete(ctx context.Context, actor ActorContext, id uuid.UUID) error
}

type transactionService struct {
	txRepo   repository.TransactionRepository
	userRepo repository.UserRepository
	audit    AuditLogService
}

func NewTransactionService(txRepo repository.TransactionRepository, userRepo repository.UserRepository, audit AuditLogService) TransactionService {
	return &transactionService{txRepo: txRepo, userRepo: userRepo, audit: audit}
}

func (s *transactionService) Create(ctx context.Context, actor ActorContext, req dto.CreateTransactionRequest) (*dto.TransactionResponse, error) {
	if sanitize.HasXSSVector(req.Title) || sanitize.HasXSSVector(req.Description) || sanitize.HasXSSVector(req.ReferenceNo) {
		return nil, apperrors.ErrInvalidInput
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "IDR"
	}

	tx := &domain.Transaction{
		ID:          uuid.New(),
		TenantID:    actor.TenantID,
		CreatedBy:   actor.UserID,
		ReferenceNo: sanitize.CleanText(req.ReferenceNo),
		Title:       sanitize.CleanText(req.Title),
		Description: sanitize.CleanText(req.Description),
		Category:    req.Category,
		Amount:      req.Amount,
		Currency:    currency,
		Status:      domain.TxStatusDraft,
	}

	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		if err := txRepo.Create(ctx, tx); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
				return apperrors.ErrConflict
			}
			return err
		}
		return writeAuditInTx(ctx, auditRepo, actor, "TX_CREATE", tx.ID, map[string]interface{}{
			"reference_no": tx.ReferenceNo,
			"amount":       tx.Amount,
			"category":     tx.Category,
		})
	})
	if err != nil {
		return nil, err
	}

	res := toTransactionResponse(*tx, nil)
	return &res, nil
}

func (s *transactionService) GetByID(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	isSuperAdmin := hasRole(actor.Roles, "superadmin")
	tx, err := s.txRepo.GetByID(ctx, actor.TenantID, id, isSuperAdmin)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	if !isSuperAdmin && !actor.CanReadAll && tx.CreatedBy != actor.UserID {
		s.recordAccessDenied(ctx, actor, id, "read_other_user_transaction")
		return nil, apperrors.ErrForbidden
	}

	actions, _ := s.txRepo.ListApprovalActions(ctx, tx.TenantID, id)
	extraIDs := make([]uuid.UUID, 0, len(actions))
	for _, a := range actions {
		extraIDs = append(extraIDs, a.ActorID)
	}
	userTenantID := tx.TenantID
	if isSuperAdmin {
		userTenantID = uuid.Nil
	}
	userMap := s.loadUserMap(ctx, userTenantID, []domain.Transaction{*tx}, extraIDs...)
	tenantMap, _ := s.txRepo.GetTenantNames(ctx, []uuid.UUID{tx.TenantID})
	res := toTransactionResponse(*tx, userMap, tenantMap)
	res.Timeline = buildTimeline(*tx, actions, userMap)
	return &res, nil
}

func (s *transactionService) GetSummary(ctx context.Context, actor ActorContext, tenantFilter string) (*dto.TransactionSummaryResponse, error) {
	if hasRole(actor.Roles, "superadmin") {
		if tenantFilter == "" {
			return s.txRepo.GetSummary(ctx, actor.TenantID, actor.UserID, actor.CanReadAll, true)
		}
		if parsed, err := uuid.Parse(tenantFilter); err == nil && parsed != uuid.Nil {
			return s.txRepo.GetSummary(ctx, parsed, actor.UserID, actor.CanReadAll)
		}
	}
	return s.txRepo.GetSummary(ctx, actor.TenantID, actor.UserID, actor.CanReadAll)
}

func (s *transactionService) ListTenants(ctx context.Context, search string, page, perPage int) ([]domain.Tenant, int64, error) {
	return s.txRepo.ListTenants(ctx, search, page, perPage)
}

func (s *transactionService) List(ctx context.Context, actor ActorContext, q dto.TransactionListQuery) ([]dto.TransactionResponse, int64, error) {
	targetTenantID := actor.TenantID
	allTenants := false
	if hasRole(actor.Roles, "superadmin") {
		if q.TenantID == "" {
			allTenants = true
		} else if parsed, err := uuid.Parse(q.TenantID); err == nil && parsed != uuid.Nil {
			targetTenantID = parsed
		}
	}
	items, total, err := s.txRepo.List(ctx, targetTenantID, actor.UserID, actor.CanReadAll, q, allTenants)
	if err != nil {
		return nil, 0, err
	}

	// N+1 Prevention: batch-load all user names & tenant names across returned items.
	userTenantID := targetTenantID
	if hasRole(actor.Roles, "superadmin") {
		userTenantID = uuid.Nil
	}
	userMap := s.loadUserMap(ctx, userTenantID, items)
	tenantIDs := make([]uuid.UUID, 0, len(items))
	seenT := make(map[uuid.UUID]struct{})
	for _, it := range items {
		if _, ok := seenT[it.TenantID]; !ok {
			seenT[it.TenantID] = struct{}{}
			tenantIDs = append(tenantIDs, it.TenantID)
		}
	}
	tenantMap, _ := s.txRepo.GetTenantNames(ctx, tenantIDs)

	out := make([]dto.TransactionResponse, len(items))
	for i, it := range items {
		out[i] = toTransactionResponse(it, userMap, tenantMap)
	}
	return out, total, nil
}

func (s *transactionService) Update(ctx context.Context, actor ActorContext, id uuid.UUID, req dto.UpdateTransactionRequest) (*dto.TransactionResponse, error) {
	if sanitize.HasXSSVector(req.Title) || sanitize.HasXSSVector(req.Description) {
		return nil, apperrors.ErrInvalidInput
	}

	var updated *domain.Transaction
	var deniedReason string
	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		tx, err := txRepo.GetByIDForUpdate(ctx, actor.TenantID, id, hasRole(actor.Roles, "superadmin"))
		if err != nil {
			return apperrors.ErrNotFound
		}
		if tx.CreatedBy != actor.UserID && !hasRole(actor.Roles, "tenant_admin") {
			deniedReason = "update_other_user_transaction"
			return apperrors.ErrForbidden
		}
		if tx.Status != domain.TxStatusDraft {
			return apperrors.ErrInvalidTransition
		}

		tx.Title = sanitize.CleanText(req.Title)
		tx.Description = sanitize.CleanText(req.Description)
		tx.Category = req.Category
		tx.Amount = req.Amount

		if err := txRepo.Update(ctx, tx); err != nil {
			return err
		}
		if err := writeAuditInTx(ctx, auditRepo, actor, "TX_UPDATE", tx.ID, map[string]interface{}{
			"amount":   tx.Amount,
			"category": tx.Category,
		}); err != nil {
			return err
		}
		updated = tx
		return nil
	})
	if err != nil {
		if deniedReason != "" {
			s.recordAccessDenied(ctx, actor, id, deniedReason)
		}
		return nil, err
	}

	res := toTransactionResponse(*updated, nil)
	return &res, nil
}

func (s *transactionService) Submit(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	var updated *domain.Transaction
	var deniedReason string
	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		tx, err := txRepo.GetByIDForUpdate(ctx, actor.TenantID, id, hasRole(actor.Roles, "superadmin"))
		if err != nil {
			return apperrors.ErrNotFound
		}
		if tx.CreatedBy != actor.UserID && !hasRole(actor.Roles, "tenant_admin") {
			deniedReason = "submit_other_user_transaction"
			return apperrors.ErrForbidden
		}
		if tx.Status != domain.TxStatusDraft {
			return apperrors.ErrInvalidTransition
		}

		now := time.Now().UTC()
		tx.Status = domain.TxStatusPending
		tx.SubmittedAt = &now

		if err := txRepo.Update(ctx, tx); err != nil {
			return err
		}
		if err := txRepo.CreateApprovalAction(ctx, &domain.ApprovalAction{
			TenantID:      actor.TenantID,
			TransactionID: tx.ID,
			ActorID:       actor.UserID,
			Action:        "submit",
		}); err != nil {
			return err
		}
		if err := writeAuditInTx(ctx, auditRepo, actor, "TX_SUBMIT", tx.ID, map[string]interface{}{
			"reference_no": tx.ReferenceNo,
		}); err != nil {
			return err
		}
		updated = tx
		return nil
	})
	if err != nil {
		if deniedReason != "" {
			s.recordAccessDenied(ctx, actor, id, deniedReason)
		}
		return nil, err
	}

	res := toTransactionResponse(*updated, nil)
	return &res, nil
}

func (s *transactionService) Approve(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	var updated *domain.Transaction
	var deniedReason string
	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		tx, err := txRepo.GetByIDForUpdate(ctx, actor.TenantID, id, hasRole(actor.Roles, "superadmin"))
		if err != nil {
			return apperrors.ErrNotFound
		}
		// Maker-checker guard: creator cannot approve their own transaction.
		if tx.CreatedBy == actor.UserID {
			deniedReason = "self_approval_blocked"
			return apperrors.ErrSelfApproval
		}
		if tx.Status != domain.TxStatusPending {
			return apperrors.ErrInvalidTransition
		}

		now := time.Now().UTC()
		tx.Status = domain.TxStatusApproved
		tx.ApprovedBy = &actor.UserID
		tx.DecidedAt = &now

		if err := txRepo.Update(ctx, tx); err != nil {
			return err
		}
		if err := txRepo.CreateApprovalAction(ctx, &domain.ApprovalAction{
			TenantID:      actor.TenantID,
			TransactionID: tx.ID,
			ActorID:       actor.UserID,
			Action:        "approve",
		}); err != nil {
			return err
		}
		if err := writeAuditInTx(ctx, auditRepo, actor, "TX_APPROVE", tx.ID, map[string]interface{}{
			"reference_no": tx.ReferenceNo,
			"amount":       tx.Amount,
		}); err != nil {
			return err
		}
		updated = tx
		return nil
	})
	if err != nil {
		if deniedReason != "" {
			s.recordAccessDenied(ctx, actor, id, deniedReason)
		}
		return nil, err
	}

	res := toTransactionResponse(*updated, nil)
	return &res, nil
}

func (s *transactionService) Reject(ctx context.Context, actor ActorContext, id uuid.UUID, req dto.RejectTransactionRequest) (*dto.TransactionResponse, error) {
	if sanitize.HasXSSVector(req.Reason) {
		return nil, apperrors.ErrInvalidInput
	}

	reason := sanitize.CleanText(req.Reason)
	var updated *domain.Transaction
	var deniedReason string
	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		tx, err := txRepo.GetByIDForUpdate(ctx, actor.TenantID, id, hasRole(actor.Roles, "superadmin"))
		if err != nil {
			return apperrors.ErrNotFound
		}
		if tx.CreatedBy == actor.UserID {
			deniedReason = "self_rejection_blocked"
			return apperrors.ErrSelfApproval
		}
		if tx.Status != domain.TxStatusPending {
			return apperrors.ErrInvalidTransition
		}

		now := time.Now().UTC()
		tx.Status = domain.TxStatusRejected
		tx.ApprovedBy = &actor.UserID
		tx.RejectionReason = &reason
		tx.DecidedAt = &now

		if err := txRepo.Update(ctx, tx); err != nil {
			return err
		}
		if err := txRepo.CreateApprovalAction(ctx, &domain.ApprovalAction{
			TenantID:      actor.TenantID,
			TransactionID: tx.ID,
			ActorID:       actor.UserID,
			Action:        "reject",
			Notes:         &reason,
		}); err != nil {
			return err
		}
		if err := writeAuditInTx(ctx, auditRepo, actor, "TX_REJECT", tx.ID, map[string]interface{}{
			"reference_no": tx.ReferenceNo,
			"reason":       reason,
		}); err != nil {
			return err
		}
		updated = tx
		return nil
	})
	if err != nil {
		if deniedReason != "" {
			s.recordAccessDenied(ctx, actor, id, deniedReason)
		}
		return nil, err
	}

	res := toTransactionResponse(*updated, nil)
	return &res, nil
}

func (s *transactionService) Cancel(ctx context.Context, actor ActorContext, id uuid.UUID) (*dto.TransactionResponse, error) {
	var updated *domain.Transaction
	var deniedReason string
	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		tx, err := txRepo.GetByIDForUpdate(ctx, actor.TenantID, id, hasRole(actor.Roles, "superadmin"))
		if err != nil {
			return apperrors.ErrNotFound
		}
		if tx.CreatedBy != actor.UserID && !hasRole(actor.Roles, "tenant_admin") {
			deniedReason = "cancel_other_user_transaction"
			return apperrors.ErrForbidden
		}
		if tx.Status != domain.TxStatusDraft && tx.Status != domain.TxStatusPending {
			return apperrors.ErrInvalidTransition
		}

		tx.Status = domain.TxStatusCancelled

		if err := txRepo.Update(ctx, tx); err != nil {
			return err
		}
		if err := txRepo.CreateApprovalAction(ctx, &domain.ApprovalAction{
			TenantID:      actor.TenantID,
			TransactionID: tx.ID,
			ActorID:       actor.UserID,
			Action:        "cancel",
		}); err != nil {
			return err
		}
		if err := writeAuditInTx(ctx, auditRepo, actor, "TX_CANCEL", tx.ID, map[string]interface{}{
			"reference_no": tx.ReferenceNo,
		}); err != nil {
			return err
		}
		updated = tx
		return nil
	})
	if err != nil {
		if deniedReason != "" {
			s.recordAccessDenied(ctx, actor, id, deniedReason)
		}
		return nil, err
	}

	res := toTransactionResponse(*updated, nil)
	return &res, nil
}

func (s *transactionService) Delete(ctx context.Context, actor ActorContext, id uuid.UUID) error {
	var deniedReason string
	err := s.txRepo.RunInTx(ctx, func(txRepo repository.TransactionRepository, auditRepo repository.AuditLogRepository) error {
		tx, err := txRepo.GetByIDForUpdate(ctx, actor.TenantID, id, hasRole(actor.Roles, "superadmin"))
		if err != nil {
			return apperrors.ErrNotFound
		}
		if tx.CreatedBy != actor.UserID && !hasRole(actor.Roles, "tenant_admin") {
			deniedReason = "delete_other_user_transaction"
			return apperrors.ErrForbidden
		}
		if tx.Status != domain.TxStatusDraft && tx.Status != domain.TxStatusCancelled {
			return apperrors.ErrInvalidTransition
		}

		if err := txRepo.SoftDelete(ctx, tx.TenantID, id); err != nil {
			return err
		}
		return writeAuditInTx(ctx, auditRepo, actor, "TX_DELETE", id, map[string]interface{}{
			"reference_no": tx.ReferenceNo,
		})
	})
	if err != nil && deniedReason != "" {
		s.recordAccessDenied(ctx, actor, id, deniedReason)
	}
	return err
}

func (s *transactionService) loadUserMap(ctx context.Context, tenantID uuid.UUID, items []domain.Transaction, extraIDs ...uuid.UUID) map[uuid.UUID]domain.User {
	if s.userRepo == nil || (len(items) == 0 && len(extraIDs) == 0) {
		return nil
	}
	seen := make(map[uuid.UUID]struct{})
	var ids []uuid.UUID
	addID := func(id uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	for _, it := range items {
		addID(it.CreatedBy)
		if it.ApprovedBy != nil {
			addID(*it.ApprovedBy)
		}
	}
	for _, id := range extraIDs {
		addID(id)
	}
	m, err := s.userRepo.GetByIDs(ctx, tenantID, ids)
	if err != nil {
		return nil
	}
	return m
}

func buildTimeline(t domain.Transaction, actions []domain.ApprovalAction, users map[uuid.UUID]domain.User) []dto.TransactionTimelineItem {
	userName := func(id uuid.UUID) string {
		if users != nil {
			if u, ok := users[id]; ok {
				return u.FullName
			}
		}
		return ""
	}

	timeline := []dto.TransactionTimelineItem{
		{
			Action:    "created",
			ActorID:   t.CreatedBy,
			ActorName: userName(t.CreatedBy),
			CreatedAt: t.CreatedAt,
		},
	}

	if len(actions) > 0 {
		for _, a := range actions {
			timeline = append(timeline, dto.TransactionTimelineItem{
				Action:    a.Action,
				ActorID:   a.ActorID,
				ActorName: userName(a.ActorID),
				Notes:     a.Notes,
				CreatedAt: a.CreatedAt,
			})
		}
		return timeline
	}

	// Fallback for legacy seeded records without explicit approval_actions rows
	if t.SubmittedAt != nil {
		timeline = append(timeline, dto.TransactionTimelineItem{
			Action:    "submit",
			ActorID:   t.CreatedBy,
			ActorName: userName(t.CreatedBy),
			CreatedAt: *t.SubmittedAt,
		})
	}
	if t.DecidedAt != nil && t.ApprovedBy != nil && (t.Status == domain.TxStatusApproved || t.Status == domain.TxStatusRejected) {
		act := "approve"
		if t.Status == domain.TxStatusRejected {
			act = "reject"
		}
		timeline = append(timeline, dto.TransactionTimelineItem{
			Action:    act,
			ActorID:   *t.ApprovedBy,
			ActorName: userName(*t.ApprovedBy),
			Notes:     t.RejectionReason,
			CreatedAt: *t.DecidedAt,
		})
	}
	return timeline
}

func (s *transactionService) recordAccessDenied(ctx context.Context, actor ActorContext, resourceID uuid.UUID, reason string) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, actor.TenantID, &actor.UserID, &actor.Email, "ACCESS_DENIED", "transaction", &resourceID, actor.Meta, map[string]interface{}{
		"reason": reason,
	})
}

func writeAuditInTx(ctx context.Context, auditRepo repository.AuditLogRepository, actor ActorContext, action string, resourceID uuid.UUID, extra map[string]interface{}) error {
	raw, _ := json.Marshal(extra)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var ipPtr, uaPtr *string
	if actor.Meta.IPAddress != "" {
		ipPtr = &actor.Meta.IPAddress
	}
	if actor.Meta.UserAgent != "" {
		uaPtr = &actor.Meta.UserAgent
	}
	return auditRepo.Create(ctx, &domain.AuditLog{
		TenantID:     actor.TenantID,
		ActorID:      &actor.UserID,
		ActorEmail:   &actor.Email,
		Action:       action,
		ResourceType: "transaction",
		ResourceID:   &resourceID,
		IPAddress:    ipPtr,
		UserAgent:    uaPtr,
		Metadata:     datatypes.JSON(raw),
	})
}

func toTransactionResponse(t domain.Transaction, users map[uuid.UUID]domain.User, tenants ...map[uuid.UUID]string) dto.TransactionResponse {
	res := dto.TransactionResponse{
		ID:              t.ID,
		TenantID:        t.TenantID,
		CreatedBy:       t.CreatedBy,
		ApprovedBy:      t.ApprovedBy,
		ReferenceNo:     t.ReferenceNo,
		Title:           t.Title,
		Description:     t.Description,
		Category:        t.Category,
		Amount:          t.Amount,
		Currency:        t.Currency,
		Status:          string(t.Status),
		RejectionReason: t.RejectionReason,
		SubmittedAt:     t.SubmittedAt,
		DecidedAt:       t.DecidedAt,
		CreatedAt:       t.CreatedAt,
		UpdatedAt:       t.UpdatedAt,
	}
	if len(tenants) > 0 && tenants[0] != nil {
		if name, ok := tenants[0][t.TenantID]; ok {
			res.TenantName = name
		}
	}
	if users != nil {
		if u, ok := users[t.CreatedBy]; ok {
			res.CreatedByName = u.FullName
		}
		if t.ApprovedBy != nil {
			if u, ok := users[*t.ApprovedBy]; ok {
				res.ApprovedByName = u.FullName
			}
		}
	}
	return res
}

func hasRole(roles []string, target string) bool {
	for _, r := range roles {
		if r == target {
			return true
		}
	}
	return false
}
