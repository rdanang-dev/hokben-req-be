package seeder

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"time"

	"github.com/art3mis/hokben-req-backend/internal/domain"
	"github.com/art3mis/hokben-req-backend/internal/pkg/password"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Seed(ctx context.Context, db *gorm.DB, bcryptCost int) error {
	perms := []domain.Permission{
		{Code: "*.all", Name: "Global Superadmin Wildcard", Resource: "*", Action: "all"},
		{Code: "transaction.create", Name: "Create Transaction", Resource: "transaction", Action: "create"},
		{Code: "transaction.read", Name: "Read Own Transactions", Resource: "transaction", Action: "read"},
		{Code: "transaction.read_all", Name: "Read All Tenant Transactions", Resource: "transaction", Action: "read_all"},
		{Code: "transaction.update", Name: "Update Transaction", Resource: "transaction", Action: "update"},
		{Code: "transaction.delete", Name: "Delete Transaction", Resource: "transaction", Action: "delete"},
		{Code: "transaction.approve", Name: "Approve/Reject Transaction", Resource: "transaction", Action: "approve"},
		{Code: "audit.read", Name: "Read Audit Logs", Resource: "audit", Action: "read"},
		{Code: "user.read", Name: "Read Tenant Users", Resource: "user", Action: "read"},
		{Code: "role.manage", Name: "Manage Authorization", Resource: "role", Action: "manage"},
	}

	for i := range perms {
		if err := db.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoNothing: true,
		}).Create(&perms[i]).Error; err != nil {
			return err
		}
	}

	var allPerms []domain.Permission
	if err := db.WithContext(ctx).Find(&allPerms).Error; err != nil {
		return err
	}
	permByCode := make(map[string]uuid.UUID, len(allPerms))
	for _, p := range allPerms {
		permByCode[p.Code] = p.ID
	}

	roleDefs := map[string][]string{
		"superadmin": {"*.all"},
		"tenant_admin": {
			"transaction.create", "transaction.read", "transaction.read_all",
			"transaction.update", "transaction.delete", "transaction.approve",
			"audit.read", "user.read", "role.manage",
		},
		"approver": {
			"transaction.read", "transaction.read_all", "transaction.approve",
		},
		"staff": {
			"transaction.create", "transaction.read", "transaction.update", "transaction.delete",
		},
		"auditor": {
			"transaction.read", "transaction.read_all", "audit.read",
		},
	}

	roleIDs := make(map[string]uuid.UUID, len(roleDefs))
	for slug := range roleDefs {
		role := domain.Role{Name: slug, Slug: slug, IsSystem: true}
		_ = db.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "slug"}},
			DoNothing: true,
		}).Create(&role).Error

		var persisted domain.Role
		if err := db.WithContext(ctx).Where("slug = ?", slug).First(&persisted).Error; err != nil {
			return err
		}
		roleIDs[slug] = persisted.ID

		for _, code := range roleDefs[slug] {
			if pid, ok := permByCode[code]; ok {
				_ = db.WithContext(ctx).Exec(
					`INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
					persisted.ID, pid,
				).Error
			}
		}
	}

	demoPass := os.Getenv("SEED_DEMO_PASSWORD")
	if demoPass == "" {
		demoPass = "Demo1234!"
	}
	hash, err := password.Hash(demoPass, bcryptCost)
	if err != nil {
		return err
	}

	tenantA := ensureTenant(ctx, db, "PT Eka Bogainti — Central Kitchen Ciracas", "hokben-hq")
	tenantBogor := ensureTenant(ctx, db, "HokBen Regional Hub — Bogor", "hokben-bogor")
	tenantJogja := ensureTenant(ctx, db, "HokBen Regional Hub — Yogyakarta", "hokben-jogja")
	tenantSurabaya := ensureTenant(ctx, db, "HokBen Regional Hub — Surabaya", "hokben-surabaya")
	tenantB := ensureTenant(ctx, db, "PT Citra Boga Kumala (Bandung Partner)", "citra-boga-bandung")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Semarang & Jateng", "hokben-semarang")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Bali & Nusra", "hokben-bali")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Medan & Sumut", "hokben-medan")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Palembang & Sumsel", "hokben-palembang")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Balikpapan & Kaltim", "hokben-kalimantan")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Makassar & Sulsel", "hokben-sulawesi")
	_ = ensureTenant(ctx, db, "HokBen Regional Hub — Bekasi & Cikarang", "hokben-bekasi")
	_ = ensureTenant(ctx, db, "Kemitraan Tani Pangalengan & Lembang", "partner-pangalengan")
	_ = ensureTenant(ctx, db, "Kemitraan Tani Ciloto & Sukabumi", "partner-ciloto")

	users := []struct {
		email     string
		fullName  string
		tenantID  uuid.UUID
		role      string
		scopeType string
	}{
		{"superadmin@hokben.local", "Superadmin Platform (Global)", tenantA.ID, "superadmin", "global"},
		{"admin@hokben.local", "Budi Santoso (Ciracas HQ Admin)", tenantA.ID, "tenant_admin", "tenant"},
		{"approver@hokben.local", "Siti Rahayu (Regional Approver)", tenantA.ID, "approver", "tenant"},
		{"staff@hokben.local", "Andi Pratama (Procurement Staff)", tenantA.ID, "staff", "tenant"},
		{"staff2@hokben.local", "Rina Kusuma (Outlet Ops Staff)", tenantA.ID, "staff", "tenant"},
		{"auditor@hokben.local", "Dewi Lestari (Internal Auditor)", tenantA.ID, "auditor", "tenant"},
		{"admin.bogor@hokben.local", "Agus Setiawan (Bogor Hub Admin)", tenantBogor.ID, "tenant_admin", "tenant"},
		{"admin.jogja@hokben.local", "Ratna Sari (Yogyakarta Hub Admin)", tenantJogja.ID, "tenant_admin", "tenant"},
		{"admin.surabaya@hokben.local", "Eko Prasetyo (Surabaya Hub Admin)", tenantSurabaya.ID, "tenant_admin", "tenant"},
		{"admin@mitra.local", "Hendra Wijaya (Bandung Partner Admin)", tenantB.ID, "tenant_admin", "tenant"},
	}

	userMap := make(map[string]domain.User, len(users))
	for _, u := range users {
		var rec domain.User
		err := db.WithContext(ctx).Where("email = ?", u.email).First(&rec).Error
		if err != nil {
			rec = domain.User{
				TenantID:     u.tenantID,
				Email:        u.email,
				PasswordHash: hash,
				FullName:     u.fullName,
				IsActive:     true,
			}
			if err := db.WithContext(ctx).Create(&rec).Error; err != nil {
				return err
			}
		} else {
			// Keep demo password consistent when re-seeding
			_ = db.WithContext(ctx).Model(&rec).Update("password_hash", hash).Error
		}

		var roleCount int64
		db.WithContext(ctx).Model(&domain.UserRole{}).
			Where("user_id = ? AND role_id = ? AND deleted_at IS NULL", rec.ID, roleIDs[u.role]).
			Count(&roleCount)
		if roleCount == 0 {
			var scopeID *uuid.UUID
			if u.scopeType == "tenant" {
				tid := u.tenantID
				scopeID = &tid
			}
			if err := db.WithContext(ctx).Create(&domain.UserRole{
				UserID:    rec.ID,
				RoleID:    roleIDs[u.role],
				ScopeType: u.scopeType,
				ScopeID:   scopeID,
			}).Error; err != nil {
				return err
			}
		}
		userMap[u.email] = rec
	}

	staffA := userMap["staff@hokben.local"]
	staffA2 := userMap["staff2@hokben.local"]
	approverA := userMap["approver@hokben.local"]
	adminA := userMap["admin@hokben.local"]
	adminB := userMap["admin@mitra.local"]

	now := time.Now().UTC()
	tSub1 := now.Add(-48 * time.Hour)
	tDec1 := now.Add(-36 * time.Hour)
	tSub2 := now.Add(-12 * time.Hour)
	tRej := now.Add(-6 * time.Hour)
	rejReason := "Duplicate vendor invoice number; please attach revised PO from Central Kitchen."

	sampleTxs := []domain.Transaction{
		{
			TenantID:    tenantA.ID,
			CreatedBy:   staffA.ID,
			ReferenceNo: "TRX-HB-2026-0001",
			Title:       "Central Kitchen Teriyaki & Yakiniku Sauce Import Batch #14",
			Description: "Pengadaan bahan baku saus marinate impor untuk Central Kitchen Ciracas (350+ outlet nasional)",
			Category:    "procurement",
			Amount:      148500000,
			Currency:    "IDR",
			Status:      domain.TxStatusPending,
			SubmittedAt: &tSub2,
		},
		{
			TenantID:    tenantA.ID,
			CreatedBy:   staffA.ID,
			ApprovedBy:  &approverA.ID,
			ReferenceNo: "TRX-HB-2026-0002",
			Title:       "Cold-Chain Logistics Distribution Jabodetabek - Surabaya",
			Description: "Settlement distribusi produk beku Ekkado, Egg Chicken Roll & Katsu ke regional Jawa Timur",
			Category:    "vendor_payout",
			Amount:      64200000,
			Currency:    "IDR",
			Status:      domain.TxStatusApproved,
			SubmittedAt: &tSub1,
			DecidedAt:   &tDec1,
		},
		{
			TenantID:    tenantA.ID,
			CreatedBy:   staffA2.ID,
			ReferenceNo: "TRX-HB-2026-0003",
			Title:       "HACCP & Halal MUI Internal Audit Travel Reimbursement",
			Description: "Biaya perjalanan dinas tim QA & Halal compliance ke outlet Bandung & Semarang",
			Category:    "reimbursement",
			Amount:      4850000,
			Currency:    "IDR",
			Status:      domain.TxStatusDraft,
		},
		{
			TenantID:    tenantA.ID,
			CreatedBy:   staffA2.ID,
			ReferenceNo: "TRX-HB-2026-0004",
			Title:       "Self-Order Kiosk & POS Thermal Printer Maintenance",
			Description: "Kontrak pemeliharaan perangkat Self-Order Kiosk 45 outlet mall Jabodetabek Q4",
			Category:    "operational",
			Amount:      37500000,
			Currency:    "IDR",
			Status:      domain.TxStatusPending,
			SubmittedAt: &tSub2,
		},
		{
			TenantID:    tenantA.ID,
			CreatedBy:   staffA.ID,
			ApprovedBy:  &adminA.ID,
			ReferenceNo: "TRX-HB-2026-0005",
			Title:       "Eco-Friendly Bento Box & Chopsticks Packaging Batch #22",
			Description: "Pembelian kemasan Bento take-away food grade bersertifikat FSC",
			Category:    "procurement",
			Amount:      92000000,
			Currency:    "IDR",
			Status:      domain.TxStatusApproved,
			SubmittedAt: &tSub1,
			DecidedAt:   &tDec1,
		},
		{
			TenantID:        tenantA.ID,
			CreatedBy:       staffA.ID,
			ApprovedBy:      &approverA.ID,
			ReferenceNo:     "TRX-HB-2026-0006",
			Title:           "Ocha & Cold Brew Dispenser Vendor Claim (Duplicate)",
			Description:     "Klaim penggantian unit dispenser Ocha cabang Pondok Indah",
			Category:        "vendor_payout",
			Amount:          12300000,
			Currency:        "IDR",
			Status:          domain.TxStatusRejected,
			RejectionReason: &rejReason,
			SubmittedAt:     &tSub1,
			DecidedAt:       &tRej,
		},
		{
			TenantID:    tenantA.ID,
			CreatedBy:   staffA2.ID,
			ReferenceNo: "TRX-HB-2026-0007",
			Title:       "Kitchen Exhaust & Fryer Safety Upgrade - Grand Indonesia",
			Description: "Peremajaan sistem ventilasi dapur & fire suppression outlet flagship",
			Category:    "operational",
			Amount:      28900000,
			Currency:    "IDR",
			Status:      domain.TxStatusCancelled,
		},
		{
			TenantID:    tenantB.ID,
			CreatedBy:   adminB.ID,
			ReferenceNo: "TRX-NCC-2026-0001",
			Title:       "Tenant B Confidential Fleet Fuel Settlement",
			Description: "Data rahasia PT Nippon Cold Chain Logistics (untuk verifikasi isolasi tenant BOLA)",
			Category:    "operational",
			Amount:      115000000,
			Currency:    "IDR",
			Status:      domain.TxStatusPending,
			SubmittedAt: &tSub2,
		},
		{
			TenantID:    tenantB.ID,
			CreatedBy:   adminB.ID,
			ReferenceNo: "TRX-NCC-2026-0002",
			Title:       "Tenant B Reefer Container Leasing Q4",
			Description: "Sewa kontainer pendingin antar-pulau (isolated tenant B)",
			Category:    "vendor_payout",
			Amount:      210000000,
			Currency:    "IDR",
			Status:      domain.TxStatusDraft,
		},
	}

	for i := range sampleTxs {
		var existing domain.Transaction
		if err := db.WithContext(ctx).
			Where("tenant_id = ? AND reference_no = ?", sampleTxs[i].TenantID, sampleTxs[i].ReferenceNo).
			First(&existing).Error; err == nil {
			continue
		}
		if err := db.WithContext(ctx).Create(&sampleTxs[i]).Error; err != nil {
			return err
		}

		// Emit initial audit trail entry for each seeded transaction
		metaBytes, _ := json.Marshal(map[string]interface{}{
			"reference_no": sampleTxs[i].ReferenceNo,
			"amount":       sampleTxs[i].Amount,
			"seeded":       true,
		})
		action := "TX_CREATE"
		if sampleTxs[i].Status == domain.TxStatusApproved {
			action = "TX_APPROVE"
		} else if sampleTxs[i].Status == domain.TxStatusRejected {
			action = "TX_REJECT"
		} else if sampleTxs[i].Status == domain.TxStatusPending {
			action = "TX_SUBMIT"
		}
		_ = db.WithContext(ctx).Create(&domain.AuditLog{
			TenantID:     sampleTxs[i].TenantID,
			ActorID:      &sampleTxs[i].CreatedBy,
			Action:       action,
			ResourceType: "transaction",
			ResourceID:   &sampleTxs[i].ID,
			Metadata:     datatypes.JSON(metaBytes),
		}).Error
	}

	return seedBulkVolume(ctx, db, tenantA.ID, tenantB.ID, staffA.ID, staffA2.ID, approverA.ID, adminB.ID)
}

// seedBulkVolume populates high-volume transactions & audit logs using Postgres generate_series
// so indexing (idx_tx_tenant_status_created, idx_tx_search_trgm, etc.) and EXPLAIN ANALYZE can be observed live.
func seedBulkVolume(ctx context.Context, db *gorm.DB, tenantA, tenantB, staffA, staffA2, approverA, adminB uuid.UUID) error {
	bulkCount := 50000
	if raw := os.Getenv("SEED_BULK_COUNT"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			bulkCount = n
		}
	}
	if bulkCount == 0 {
		return nil
	}

	var existingCount int64
	if err := db.WithContext(ctx).Model(&domain.Transaction{}).Count(&existingCount).Error; err != nil {
		return err
	}
	if existingCount >= int64(bulkCount) {
		return nil
	}

	txSQL := `
INSERT INTO transactions (
	tenant_id, created_by, approved_by, reference_no, title, description, category, amount, currency, status, submitted_at, decided_at, created_at, updated_at
)
SELECT
	CASE WHEN g % 5 = 0 THEN ?::uuid ELSE ?::uuid END,
	CASE
		WHEN g % 5 = 0 THEN ?::uuid
		WHEN g % 2 = 0 THEN ?::uuid
		ELSE ?::uuid
	END,
	CASE WHEN (g % 4) = 2 THEN ?::uuid ELSE NULL END,
	'TRX-VOL-' || lpad(g::text, 6, '0'),
	(ARRAY[
		'Central Kitchen Teriyaki Supply Batch #',
		'Eco Bento Box & Chopsticks Outlet Restock #',
		'Cold-Chain Logistics Distribution Route #',
		'Self-Order Kiosk POS Maintenance #',
		'HACCP & Halal Compliance Store Audit #'
	])[1 + (g % 5)] || g::text,
	'Automated high-volume seeded transaction for multi-tenant index & EXPLAIN ANALYZE verification #' || g::text,
	CASE
		WHEN ((g * 17 + g / 3) % 100) < 38 THEN 'procurement'
		WHEN ((g * 17 + g / 3) % 100) < 65 THEN 'operational'
		WHEN ((g * 17 + g / 3) % 100) < 86 THEN 'vendor_payout'
		ELSE 'reimbursement'
	END,
	(250000 + ((g * 137) % 95000000))::numeric(18,2),
	'IDR',
	CASE
		WHEN ((g * 7 + g / 4) % 100) < 65 THEN 'approved'
		WHEN ((g * 7 + g / 4) % 100) < 80 THEN 'pending'
		WHEN ((g * 7 + g / 4) % 100) < 90 THEN 'draft'
		WHEN ((g * 7 + g / 4) % 100) < 97 THEN 'rejected'
		ELSE 'cancelled'
	END,
	CASE WHEN ((g * 7 + g / 4) % 100) < 80 OR ((g * 7 + g / 4) % 100) >= 90 THEN now() - ((g % 90) || ' days')::interval ELSE NULL END,
	CASE WHEN ((g * 7 + g / 4) % 100) < 65 OR (((g * 7 + g / 4) % 100) >= 90 AND ((g * 7 + g / 4) % 100) < 97) THEN now() - ((g % 45) || ' days')::interval ELSE NULL END,
	now() - ((g * 30) || ' seconds')::interval,
	now() - ((g * 30) || ' seconds')::interval
FROM generate_series(1, ?) AS g
ON CONFLICT (tenant_id, reference_no) DO NOTHING;
`
	if err := db.WithContext(ctx).Exec(txSQL, tenantB, tenantA, adminB, staffA, staffA2, approverA, bulkCount).Error; err != nil {
		return err
	}

	auditSQL := `
INSERT INTO audit_logs (tenant_id, actor_id, actor_email, action, resource_type, resource_id, metadata, created_at)
SELECT
	t.tenant_id,
	t.created_by,
	CASE WHEN t.tenant_id = ?::uuid THEN 'admin@mitra.local' ELSE 'staff@hokben.local' END,
	(ARRAY['TX_CREATE', 'TX_SUBMIT', 'TX_APPROVE', 'TX_REJECT'])[1 + (row_number() OVER () % 4)],
	'transaction',
	t.id,
	jsonb_build_object('reference_no', t.reference_no, 'bulk', true),
	t.created_at
FROM transactions t
WHERE t.reference_no LIKE 'TRX-VOL-%'
LIMIT 5000
ON CONFLICT DO NOTHING;
`
	_ = db.WithContext(ctx).Exec(auditSQL, tenantB).Error

	// Backfill approval_actions timeline rows for pending/approved/rejected transactions
	actionsSQL := `
INSERT INTO approval_actions (tenant_id, transaction_id, actor_id, action, created_at)
SELECT t.tenant_id, t.id, t.created_by, 'submit', COALESCE(t.submitted_at, t.created_at)
FROM transactions t
WHERE t.deleted_at IS NULL
  AND t.status IN ('pending', 'approved', 'rejected')
  AND NOT EXISTS (
    SELECT 1 FROM approval_actions a WHERE a.transaction_id = t.id AND a.action = 'submit'
  );

INSERT INTO approval_actions (tenant_id, transaction_id, actor_id, action, notes, created_at)
SELECT t.tenant_id, t.id, COALESCE(t.approved_by, t.created_by),
       CASE WHEN t.status = 'approved' THEN 'approve' ELSE 'reject' END,
       CASE WHEN t.status = 'rejected' THEN COALESCE(t.rejection_reason, 'Budget exceeded / incomplete supporting docs') ELSE NULL END,
       COALESCE(t.decided_at, t.updated_at)
FROM transactions t
WHERE t.deleted_at IS NULL
  AND t.status IN ('approved', 'rejected')
  AND NOT EXISTS (
    SELECT 1 FROM approval_actions a WHERE a.transaction_id = t.id AND a.action IN ('approve', 'reject')
  );
`
	_ = db.WithContext(ctx).Exec(actionsSQL).Error
	_ = db.WithContext(ctx).Exec("ANALYZE transactions; ANALYZE audit_logs; ANALYZE approval_actions;").Error
	return nil
}

func ensureTenant(ctx context.Context, db *gorm.DB, name, slug string) domain.Tenant {
	var t domain.Tenant
	if err := db.WithContext(ctx).Where("slug = ?", slug).First(&t).Error; err == nil {
		return t
	}
	t = domain.Tenant{Name: name, Slug: slug, IsActive: true}
	_ = db.WithContext(ctx).Create(&t).Error
	return t
}
