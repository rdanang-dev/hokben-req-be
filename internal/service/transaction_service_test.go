package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/dto"
	apperrors "github.com/art3mis/hokben-req-backend/internal/pkg/errors"
	"github.com/art3mis/hokben-req-backend/internal/repository"
	"github.com/art3mis/hokben-req-backend/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeTxRepo struct {
	store map[uuid.UUID]*domain.Transaction
}

func newFakeTxRepo() *fakeTxRepo {
	return &fakeTxRepo{store: make(map[uuid.UUID]*domain.Transaction)}
}

func (r *fakeTxRepo) Create(_ context.Context, tx *domain.Transaction) error {
	r.store[tx.ID] = tx
	return nil
}

func (r *fakeTxRepo) GetByID(_ context.Context, tenantID, id uuid.UUID, allTenants ...bool) (*domain.Transaction, error) {
	tx, ok := r.store[id]
	if !ok || ((len(allTenants) == 0 || !allTenants[0]) && tx.TenantID != tenantID) {
		return nil, errors.New("not found")
	}
	cp := *tx
	return &cp, nil
}

func (r *fakeTxRepo) GetByIDForUpdate(ctx context.Context, tenantID, id uuid.UUID, allTenants ...bool) (*domain.Transaction, error) {
	return r.GetByID(ctx, tenantID, id, allTenants...)
}

func (r *fakeTxRepo) GetSummary(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ bool, _ ...bool) (*dto.TransactionSummaryResponse, error) {
	return &dto.TransactionSummaryResponse{}, nil
}

func (r *fakeTxRepo) List(_ context.Context, tenantID, userID uuid.UUID, canReadAll bool, _ dto.TransactionListQuery, _ ...bool) ([]domain.Transaction, int64, error) {
	var out []domain.Transaction
	for _, tx := range r.store {
		if tx.TenantID != tenantID {
			continue
		}
		if !canReadAll && tx.CreatedBy != userID {
			continue
		}
		out = append(out, *tx)
	}
	return out, int64(len(out)), nil
}

func (r *fakeTxRepo) Update(_ context.Context, tx *domain.Transaction) error {
	r.store[tx.ID] = tx
	return nil
}

func (r *fakeTxRepo) SoftDelete(_ context.Context, tenantID, id uuid.UUID) error {
	tx, ok := r.store[id]
	if ok && tx.TenantID == tenantID {
		delete(r.store, id)
	}
	return nil
}

func (r *fakeTxRepo) CreateApprovalAction(_ context.Context, _ *domain.ApprovalAction) error {
	return nil
}

func (r *fakeTxRepo) ListApprovalActions(_ context.Context, _, _ uuid.UUID) ([]domain.ApprovalAction, error) {
	return nil, nil
}

func (r *fakeTxRepo) GetTenantNames(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]string, error) {
	return map[uuid.UUID]string{}, nil
}

func (r *fakeTxRepo) ListTenants(_ context.Context, _ string, _, _ int) ([]domain.Tenant, int64, error) {
	return nil, 0, nil
}

func (r *fakeTxRepo) RunInTx(_ context.Context, fn func(repository.TransactionRepository, repository.AuditLogRepository) error) error {
	return fn(r, &fakeAuditRepo{})
}

type fakeAuditRepo struct {
	logs []domain.AuditLog
}

func (a *fakeAuditRepo) Create(_ context.Context, log *domain.AuditLog) error {
	a.logs = append(a.logs, *log)
	return nil
}

func (a *fakeAuditRepo) List(_ context.Context, _ uuid.UUID, _ dto.AuditLogListQuery) ([]domain.AuditLog, int64, error) {
	return a.logs, int64(len(a.logs)), nil
}

func (a *fakeAuditRepo) GetSummary(_ context.Context, _ uuid.UUID) (*dto.AuditLogSummaryResponse, error) {
	return &dto.AuditLogSummaryResponse{}, nil
}

func (a *fakeAuditRepo) GetByID(_ context.Context, _ uuid.UUID, _ uuid.UUID) (*domain.AuditLog, error) {
	return nil, errors.New("not found")
}

func TestTransactionService_BOLAAndMakerChecker(t *testing.T) {
	ctx := context.Background()
	repo := newFakeTxRepo()
	auditSvc := service.NewAuditLogService(&fakeAuditRepo{})
	svc := service.NewTransactionService(repo, nil, auditSvc)

	tenantA := uuid.New()
	tenantB := uuid.New()
	staff1 := service.ActorContext{UserID: uuid.New(), TenantID: tenantA, Email: "s1@a.com", Roles: []string{"staff"}}
	staff2 := service.ActorContext{UserID: uuid.New(), TenantID: tenantA, Email: "s2@a.com", Roles: []string{"staff"}}
	approverA := service.ActorContext{UserID: uuid.New(), TenantID: tenantA, Email: "app@a.com", CanReadAll: true, Roles: []string{"approver"}}
	adminB := service.ActorContext{UserID: uuid.New(), TenantID: tenantB, Email: "admin@b.com", CanReadAll: true, Roles: []string{"tenant_admin"}}

	// XSS rejected
	_, err := svc.Create(ctx, staff1, dto.CreateTransactionRequest{
		ReferenceNo: "TRX-1",
		Title:       "<script>alert(1)</script>",
		Category:    "procurement",
		Amount:      1000,
	})
	assert.ErrorIs(t, err, apperrors.ErrInvalidInput)

	// Staff 1 creates transaction
	created, err := svc.Create(ctx, staff1, dto.CreateTransactionRequest{
		ReferenceNo: "TRX-100",
		Title:       "Bento Packaging",
		Category:    "procurement",
		Amount:      500000,
	})
	require.NoError(t, err)
	assert.Equal(t, "draft", created.Status)

	// Same-tenant BOLA: Staff 2 cannot read or update Staff 1's transaction
	_, err = svc.GetByID(ctx, staff2, created.ID)
	assert.ErrorIs(t, err, apperrors.ErrForbidden)

	_, err = svc.Update(ctx, staff2, created.ID, dto.UpdateTransactionRequest{
		Title:    "Tampered",
		Category: "procurement",
		Amount:   1,
	})
	assert.ErrorIs(t, err, apperrors.ErrForbidden)

	// Cross-tenant BOLA: Tenant B admin cannot even find Tenant A's transaction
	_, err = svc.GetByID(ctx, adminB, created.ID)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)

	// Staff 1 submits -> pending
	submitted, err := svc.Submit(ctx, staff1, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "pending", submitted.Status)

	// Maker-checker: Staff 1 cannot approve own transaction even if calling Approve
	_, err = svc.Approve(ctx, staff1, created.ID)
	assert.ErrorIs(t, err, apperrors.ErrSelfApproval)

	// Approver in Tenant A approves -> approved
	approved, err := svc.Approve(ctx, approverA, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "approved", approved.Status)
}
