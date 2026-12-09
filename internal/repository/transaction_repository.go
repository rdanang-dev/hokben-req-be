package repository

import (
	"context"
	"strings"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var allowedTxSortColumns = map[string]string{
	"created_at":   "created_at",
	"amount":       "amount",
	"status":       "status",
	"reference_no": "reference_no",
}

type TransactionRepository interface {
	Create(ctx context.Context, tx *domain.Transaction) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Transaction, error)
	List(ctx context.Context, tenantID, userID uuid.UUID, canReadAll bool, query dto.TransactionListQuery) ([]domain.Transaction, int64, error)
	Update(ctx context.Context, tx *domain.Transaction) error
	SoftDelete(ctx context.Context, tenantID, id uuid.UUID) error
	CreateApprovalAction(ctx context.Context, action *domain.ApprovalAction) error
	RunInTx(ctx context.Context, fn func(txRepo TransactionRepository, auditRepo AuditLogRepository) error) error
}

type transactionRepository struct {
	db *gorm.DB
}

func NewTransactionRepository(db *gorm.DB) TransactionRepository {
	return &transactionRepository{db: db}
}

func (r *transactionRepository) RunInTx(ctx context.Context, fn func(txRepo TransactionRepository, auditRepo AuditLogRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&transactionRepository{db: tx}, &auditLogRepository{db: tx})
	})
}

func (r *transactionRepository) Create(ctx context.Context, tx *domain.Transaction) error {
	return r.db.WithContext(ctx).Create(tx).Error
}

func (r *transactionRepository) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Transaction, error) {
	var tx domain.Transaction
	err := ScopeByTenant(r.db.WithContext(ctx), tenantID).
		Where("id = ?", id).
		First(&tx).Error
	if err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *transactionRepository) List(ctx context.Context, tenantID, userID uuid.UUID, canReadAll bool, q dto.TransactionListQuery) ([]domain.Transaction, int64, error) {
	base := ScopeTransactionAccess(r.db.WithContext(ctx).Model(&domain.Transaction{}), tenantID, userID, canReadAll)

	if q.Status != "" {
		base = base.Where("status = ?", q.Status)
	}
	if q.Category != "" {
		base = base.Where("category = ?", q.Category)
	}
	if search := strings.TrimSpace(q.Search); search != "" {
		like := "%" + search + "%"
		base = base.Where("(reference_no || ' ' || title) ILIKE ?", like)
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
		perPage = 10
	}
	if perPage > 100 {
		perPage = 100
	}

	sortCol := "created_at"
	if col, ok := allowedTxSortColumns[q.SortBy]; ok {
		sortCol = col
	}
	sortDir := "DESC"
	if strings.EqualFold(q.SortDir, "asc") {
		sortDir = "ASC"
	}

	var items []domain.Transaction
	err := base.Order(sortCol + " " + sortDir + ", id DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&items).Error
	return items, total, err
}

func (r *transactionRepository) Update(ctx context.Context, tx *domain.Transaction) error {
	return ScopeByTenant(r.db.WithContext(ctx), tx.TenantID).
		Where("id = ?", tx.ID).
		Save(tx).Error
}

func (r *transactionRepository) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) error {
	return ScopeByTenant(r.db.WithContext(ctx), tenantID).
		Where("id = ?", id).
		Delete(&domain.Transaction{}).Error
}

func (r *transactionRepository) CreateApprovalAction(ctx context.Context, action *domain.ApprovalAction) error {
	return r.db.WithContext(ctx).Create(action).Error
}
