CREATE EXTENSION IF NOT EXISTS btree_gin;

-- Tenant-scoped Trigram GIN index on transactions (filters tenant_id inside GIN before heap access)
CREATE INDEX IF NOT EXISTS idx_tx_tenant_search_trgm
    ON transactions USING gin (tenant_id, (reference_no || ' ' || title) gin_trgm_ops)
    WHERE deleted_at IS NULL;

-- Tenant-scoped Full-Text Search GIN index (tsvector) on transactions
CREATE INDEX IF NOT EXISTS idx_tx_tenant_search_fts
    ON transactions USING gin (
        tenant_id,
        to_tsvector('simple', reference_no || ' ' || title || ' ' || COALESCE(description, ''))
    )
    WHERE deleted_at IS NULL;

-- Tenant-scoped Trigram GIN index on audit_logs
CREATE INDEX IF NOT EXISTS idx_audit_tenant_search_trgm
    ON audit_logs USING gin (
        tenant_id,
        (COALESCE(actor_email, '') || ' ' || action || ' ' || resource_type) gin_trgm_ops
    );
