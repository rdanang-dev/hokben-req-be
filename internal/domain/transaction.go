package domain

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type TransactionStatus string

const (
	TxStatusDraft     TransactionStatus = "draft"
	TxStatusPending   TransactionStatus = "pending"
	TxStatusApproved  TransactionStatus = "approved"
	TxStatusRejected  TransactionStatus = "rejected"
	TxStatusCancelled TransactionStatus = "cancelled"
)

type Transaction struct {
	ID              uuid.UUID         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID        uuid.UUID         `gorm:"type:uuid;not null;index" json:"tenant_id"`
	CreatedBy       uuid.UUID         `gorm:"type:uuid;not null;index" json:"created_by"`
	ApprovedBy      *uuid.UUID        `gorm:"type:uuid" json:"approved_by,omitempty"`
	ReferenceNo     string            `gorm:"size:64;not null" json:"reference_no"`
	Title           string            `gorm:"size:200;not null" json:"title"`
	Description     string            `gorm:"type:text;not null;default:''" json:"description"`
	Category        string            `gorm:"size:64;not null" json:"category"`
	Amount          float64           `gorm:"type:numeric(18,2);not null" json:"amount"`
	Currency        string            `gorm:"size:3;not null;default:'IDR'" json:"currency"`
	Status          TransactionStatus `gorm:"size:24;not null;default:'draft'" json:"status"`
	RejectionReason *string           `gorm:"type:text" json:"rejection_reason,omitempty"`
	SubmittedAt     *time.Time        `json:"submitted_at,omitempty"`
	DecidedAt       *time.Time        `json:"decided_at,omitempty"`
	CreatedAt       time.Time         `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time         `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt       gorm.DeletedAt    `gorm:"index" json:"deleted_at,omitempty"`
}

type ApprovalAction struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID      uuid.UUID `gorm:"type:uuid;not null" json:"tenant_id"`
	TransactionID uuid.UUID `gorm:"type:uuid;not null" json:"transaction_id"`
	ActorID       uuid.UUID `gorm:"type:uuid;not null" json:"actor_id"`
	Action        string    `gorm:"size:24;not null" json:"action"`
	Notes         *string   `gorm:"type:text" json:"notes,omitempty"`
	CreatedAt     time.Time `gorm:"autoCreateTime" json:"created_at"`
}

type AuditLog struct {
	ID           uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID     uuid.UUID      `gorm:"type:uuid;not null" json:"tenant_id"`
	ActorID      *uuid.UUID     `gorm:"type:uuid" json:"actor_id,omitempty"`
	ActorEmail   *string        `gorm:"size:255" json:"actor_email,omitempty"`
	Action       string         `gorm:"size:64;not null" json:"action"`
	ResourceType string         `gorm:"size:64;not null" json:"resource_type"`
	ResourceID   *uuid.UUID     `gorm:"type:uuid" json:"resource_id,omitempty"`
	IPAddress    *string        `gorm:"type:inet" json:"ip_address,omitempty"`
	UserAgent    *string        `gorm:"type:text" json:"user_agent,omitempty"`
	Metadata     datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'" json:"metadata"`
	CreatedAt    time.Time      `gorm:"autoCreateTime" json:"created_at"`
}
