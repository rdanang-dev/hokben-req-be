package repository

import (
	"context"
	"strings"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/pkg/sanitize"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AuditLogRepository interface {
	Create(ctx context.Context, log *domain.AuditLog) error
	List(ctx context.Context, tenantID uuid.UUID, q dto.AuditLogListQuery) ([]domain.AuditLog, int64, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.AuditLog, error)
}

type auditLogRepository struct {
	db *gorm.DB
}

func NewAuditLogRepository(db *gorm.DB) AuditLogRepository {
	return &auditLogRepository{db: db}
}

func (r *auditLogRepository) Create(ctx context.Context, log *domain.AuditLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *auditLogRepository) List(ctx context.Context, tenantID uuid.UUID, q dto.AuditLogListQuery) ([]domain.AuditLog, int64, error) {
	base := ScopeByTenant(r.db.WithContext(ctx).Model(&domain.AuditLog{}), tenantID)

	if q.Action != "" {
		base = base.Where("action = ?", q.Action)
	}
	if q.ResourceType != "" {
		base = base.Where("resource_type = ?", q.ResourceType)
	}
	if s := strings.TrimSpace(q.Search); s != "" {
		like := "%" + sanitize.EscapeLikePattern(s) + "%"
		base = base.Where(`(COALESCE(actor_email, '') || ' ' || action || ' ' || resource_type) ILIKE ? ESCAPE '\'`, like)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := q.Page
	if page < 1 {
		page = 1
	}
	perPage := q.PerPage
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}

	var items []domain.AuditLog
	err := base.Order("created_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&items).Error
	return items, total, err
}

func (r *auditLogRepository) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.AuditLog, error) {
	var item domain.AuditLog
	err := ScopeByTenant(r.db.WithContext(ctx), tenantID).
		Where("id = ?", id).
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}
