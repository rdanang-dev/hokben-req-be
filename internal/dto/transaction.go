package dto

import (
	"time"

	"github.com/google/uuid"
)

type CreateTransactionRequest struct {
	ReferenceNo string  `json:"reference_no" binding:"required,min=3,max=64"`
	Title       string  `json:"title" binding:"required,min=3,max=200"`
	Description string  `json:"description" binding:"max=2000"`
	Category    string  `json:"category" binding:"required,oneof=procurement reimbursement vendor_payout operational"`
	Amount      float64 `json:"amount" binding:"required,gt=0"`
	Currency    string  `json:"currency" binding:"omitempty,len=3"`
}

type UpdateTransactionRequest struct {
	Title       string  `json:"title" binding:"required,min=3,max=200"`
	Description string  `json:"description" binding:"max=2000"`
	Category    string  `json:"category" binding:"required,oneof=procurement reimbursement vendor_payout operational"`
	Amount      float64 `json:"amount" binding:"required,gt=0"`
}

type RejectTransactionRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=500"`
}

type TransactionListQuery struct {
	Page      int    `form:"page"`
	PerPage   int    `form:"per_page"`
	TenantID  string `form:"tenant_id" binding:"omitempty,uuid"`
	Status    string `form:"status" binding:"omitempty,oneof=draft pending approved rejected cancelled"`
	Category string `form:"category" binding:"omitempty,oneof=procurement reimbursement vendor_payout operational"`
	Search    string `form:"search" binding:"max=100"`
	StartDate string `form:"start_date" binding:"omitempty,len=10"`
	EndDate   string `form:"end_date" binding:"omitempty,len=10"`
	SortBy    string `form:"sort_by" binding:"omitempty,oneof=created_at amount status reference_no"`
	SortDir   string `form:"sort_dir" binding:"omitempty,oneof=asc desc"`
}

type CategoryBreakdown struct {
	Procurement   int64 `json:"procurement"`
	VendorPayout  int64 `json:"vendor_payout"`
	Reimbursement int64 `json:"reimbursement"`
	Operational   int64 `json:"operational"`
}

type TransactionSummaryResponse struct {
	Total      int64                        `json:"total"`
	Pending    int64                        `json:"pending"`
	Approved   int64                        `json:"approved"`
	Drafts     int64                        `json:"drafts"`
	Rejected   int64                        `json:"rejected"`
	Cancelled  int64                        `json:"cancelled"`
	Categories map[string]CategoryBreakdown `json:"categories,omitempty"`
}

type TransactionTimelineItem struct {
	Action    string    `json:"action"`
	ActorID   uuid.UUID `json:"actor_id"`
	ActorName string    `json:"actor_name,omitempty"`
	Notes     *string   `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type TransactionResponse struct {
	ID              uuid.UUID                 `json:"id"`
	TenantID        uuid.UUID                 `json:"tenant_id"`
	TenantName      string                    `json:"tenant_name,omitempty"`
	CreatedBy       uuid.UUID                 `json:"created_by"`
	CreatedByName   string                    `json:"created_by_name,omitempty"`
	ApprovedBy      *uuid.UUID                `json:"approved_by,omitempty"`
	ApprovedByName  string                    `json:"approved_by_name,omitempty"`
	ReferenceNo     string                    `json:"reference_no"`
	Title           string                    `json:"title"`
	Description     string                    `json:"description"`
	Category        string                    `json:"category"`
	Amount          float64                   `json:"amount"`
	Currency        string                    `json:"currency"`
	Status          string                    `json:"status"`
	RejectionReason *string                   `json:"rejection_reason,omitempty"`
	SubmittedAt     *time.Time                `json:"submitted_at,omitempty"`
	DecidedAt       *time.Time                `json:"decided_at,omitempty"`
	CreatedAt       time.Time                 `json:"created_at"`
	UpdatedAt       time.Time                 `json:"updated_at"`
	Timeline        []TransactionTimelineItem `json:"timeline,omitempty"`
}

type AuditLogSummaryResponse struct {
	Total        int64 `json:"total"`
	AuthLogin    int64 `json:"auth_login"`
	TxCreate     int64 `json:"tx_create"`
	TxSubmit     int64 `json:"tx_submit"`
	TxApprove    int64 `json:"tx_approve"`
	TxReject     int64 `json:"tx_reject"`
	AccessDenied int64 `json:"access_denied"`
}

type AuditLogListQuery struct {
	Page         int    `form:"page"`
	PerPage      int    `form:"per_page"`
	Action       string `form:"action" binding:"max=64"`
	ResourceType string `form:"resource_type" binding:"max=64"`
	Search       string `form:"search" binding:"max=100"`
	StartDate    string `form:"start_date" binding:"omitempty,len=10"`
	EndDate      string `form:"end_date" binding:"omitempty,len=10"`
}

type AuditLogResponse struct {
	ID           uuid.UUID   `json:"id"`
	TenantID     uuid.UUID   `json:"tenant_id"`
	ActorID      *uuid.UUID  `json:"actor_id,omitempty"`
	ActorEmail   *string     `json:"actor_email,omitempty"`
	Action       string      `json:"action"`
	ResourceType string      `json:"resource_type"`
	ResourceID   *uuid.UUID  `json:"resource_id,omitempty"`
	IPAddress    *string     `json:"ip_address,omitempty"`
	Metadata     interface{} `json:"metadata,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
}
