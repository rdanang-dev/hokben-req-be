package repository

import (
	"context"
	"strings"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	"github.com/art3mis/hokben-req-backend/internal/pkg/sanitize"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	GetByIDForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Transaction, error)
	List(ctx context.Context, tenantID, userID uuid.UUID, canReadAll bool, query dto.TransactionListQuery) ([]domain.Transaction, int64, error)
	Update(ctx context.Context, tx *domain.Transaction) error
	SoftDelete(ctx context.Context, tenantID, id uuid.UUID) error
	CreateApprovalAction(ctx context.Context, action *domain.ApprovalAction) error
	ListApprovalActions(ctx context.Context, tenantID, transactionID uuid.UUID) ([]domain.ApprovalAction, error)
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

// GetByIDForUpdate acquires a row-level FOR UPDATE lock inside an active transaction to prevent concurrent transition races.
func (r *transactionRepository) GetByIDForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Transaction, error) {
	var tx domain.Transaction
	err := ScopeByTenant(r.db.WithContext(ctx), tenantID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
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

	search := strings.TrimSpace(q.Search)
	if search != "" {
		like := "%" + sanitize.EscapeLikePattern(search) + "%"
		if len([]rune(search)) >= 3 {
			base = base.Where(
				`((reference_no || ' ' || title) ILIKE ? ESCAPE '\' OR to_tsvector('simple', reference_no || ' ' || title || ' ' || COALESCE(description, '')) @@ websearch_to_tsquery('simple', ?) OR (? <% (reference_no || ' ' || title)))`,
				like, search, search,
			)
		} else {
			base = base.Where(`(reference_no || ' ' || title) ILIKE ? ESCAPE '\'`, like)
		}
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

	query := base
	if col, ok := allowedTxSortColumns[q.SortBy]; ok {
		sortDir := "DESC"
		if strings.EqualFold(q.SortDir, "asc") {
			sortDir = "ASC"
		}
		query = query.Order(col + " " + sortDir + ", id DESC")
	} else if search != "" {
		// Rank hybrid search hits by combined FTS relevance + trigram word similarity.
		query = query.Order(clause.Expr{
			SQL:  `(ts_rank(to_tsvector('simple', reference_no || ' ' || title || ' ' || COALESCE(description, '')), websearch_to_tsquery('simple', ?)) + word_similarity(?, reference_no || ' ' || title)) DESC, created_at DESC, id DESC`,
			Vars: []interface{}{search, search},
		})
	} else {
		query = query.Order("created_at DESC, id DESC")
	}

	var items []domain.Transaction
	err := query.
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

func (r *transactionRepository) ListApprovalActions(ctx context.Context, tenantID, transactionID uuid.UUID) ([]domain.ApprovalAction, error) {
	var actions []domain.ApprovalAction
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND transaction_id = ?", tenantID, transactionID).
		Order("created_at ASC").
		Find(&actions).Error
	return actions, err
}
