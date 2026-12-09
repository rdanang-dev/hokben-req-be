package repository

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ScopeByTenant enforces fail-closed multi-tenant isolation at the query layer.
func ScopeByTenant(query *gorm.DB, tenantID uuid.UUID) *gorm.DB {
	if tenantID == uuid.Nil {
		return query.Where("1 = 0")
	}
	return query.Where("tenant_id = ?", tenantID)
}

// ScopeTransactionAccess enforces both tenant isolation and user-level BOLA protection.
// Staff without transaction.read_all can only query rows they created.
func ScopeTransactionAccess(query *gorm.DB, tenantID, userID uuid.UUID, canReadAll bool) *gorm.DB {
	if tenantID == uuid.Nil || userID == uuid.Nil {
		return query.Where("1 = 0")
	}
	q := query.Where("tenant_id = ?", tenantID)
	if !canReadAll {
		q = q.Where("created_by = ?", userID)
	}
	return q
}
