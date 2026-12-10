package service

import (
	"context"
	"encoding/json"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type AuditMeta struct {
	IPAddress string
	UserAgent string
}

type AuditLogService interface {
	Record(ctx context.Context, tenantID uuid.UUID, actorID *uuid.UUID, actorEmail *string, action, resourceType string, resourceID *uuid.UUID, meta AuditMeta, extra map[string]interface{})
	List(ctx context.Context, tenantID uuid.UUID, q dto.AuditLogListQuery) ([]dto.AuditLogResponse, int64, error)
	GetSummary(ctx context.Context, tenantID uuid.UUID) (*dto.AuditLogSummaryResponse, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*dto.AuditLogResponse, error)
}

type auditLogService struct {
	repo repository.AuditLogRepository
}

func NewAuditLogService(repo repository.AuditLogRepository) AuditLogService {
	return &auditLogService{repo: repo}
}

func (s *auditLogService) Record(ctx context.Context, tenantID uuid.UUID, actorID *uuid.UUID, actorEmail *string, action, resourceType string, resourceID *uuid.UUID, meta AuditMeta, extra map[string]interface{}) {
	if tenantID == uuid.Nil {
		return
	}
	raw, _ := json.Marshal(extra)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var ipPtr *string
	if meta.IPAddress != "" {
		ipPtr = &meta.IPAddress
	}
	var uaPtr *string
	if meta.UserAgent != "" {
		uaPtr = &meta.UserAgent
	}

	_ = s.repo.Create(ctx, &domain.AuditLog{
		TenantID:     tenantID,
		ActorID:      actorID,
		ActorEmail:   actorEmail,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		IPAddress:    ipPtr,
		UserAgent:    uaPtr,
		Metadata:     datatypes.JSON(raw),
	})
}

func (s *auditLogService) List(ctx context.Context, tenantID uuid.UUID, q dto.AuditLogListQuery) ([]dto.AuditLogResponse, int64, error) {
	items, total, err := s.repo.List(ctx, tenantID, q)
	if err != nil {
		return nil, 0, err
	}
	out := make([]dto.AuditLogResponse, len(items))
	for i, it := range items {
		out[i] = toAuditLogResponse(it)
	}
	return out, total, nil
}

func (s *auditLogService) GetSummary(ctx context.Context, tenantID uuid.UUID) (*dto.AuditLogSummaryResponse, error) {
	return s.repo.GetSummary(ctx, tenantID)
}

func (s *auditLogService) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*dto.AuditLogResponse, error) {
	item, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	res := toAuditLogResponse(*item)
	return &res, nil
}

func toAuditLogResponse(a domain.AuditLog) dto.AuditLogResponse {
	var meta interface{}
	if len(a.Metadata) > 0 {
		_ = json.Unmarshal(a.Metadata, &meta)
	}
	return dto.AuditLogResponse{
		ID:           a.ID,
		TenantID:     a.TenantID,
		ActorID:      a.ActorID,
		ActorEmail:   a.ActorEmail,
		Action:       a.Action,
		ResourceType: a.ResourceType,
		ResourceID:   a.ResourceID,
		IPAddress:    a.IPAddress,
		Metadata:     meta,
		CreatedAt:    a.CreatedAt,
	}
}
