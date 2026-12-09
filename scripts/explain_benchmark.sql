-- Benchmark script to verify index usage on high-volume multi-tenant queries.
-- Usage: psql "$DB_DSN" -f scripts/explain_benchmark.sql

-- 1. Filtered & paginated tenant transaction list (uses idx_tx_tenant_status_created)
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, tenant_id, created_by, reference_no, title, category, amount, status, created_at
FROM transactions
WHERE deleted_at IS NULL
  AND tenant_id = (SELECT id FROM tenants LIMIT 1)
  AND status = 'pending'
ORDER BY created_at DESC, id DESC
LIMIT 20 OFFSET 0;

-- 2. Trigram substring search across reference_no and title (uses idx_tx_search_trgm)
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, reference_no, title, amount, status
FROM transactions
WHERE deleted_at IS NULL
  AND tenant_id = (SELECT id FROM tenants LIMIT 1)
  AND (reference_no || ' ' || title) ILIKE '%Bento%'
ORDER BY created_at DESC
LIMIT 20;

-- 3. Staff BOLA-scoped query (uses idx_tx_tenant_creator_created)
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, reference_no, title, status, created_at
FROM transactions
WHERE deleted_at IS NULL
  AND tenant_id = (SELECT id FROM tenants LIMIT 1)
  AND created_by = (SELECT id FROM users LIMIT 1)
ORDER BY created_at DESC
LIMIT 20;

-- 4. Immutable audit log timeline query (uses idx_audit_tenant_action_created)
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, actor_email, action, resource_type, resource_id, created_at
FROM audit_logs
WHERE tenant_id = (SELECT id FROM tenants LIMIT 1)
  AND action = 'TX_APPROVE'
ORDER BY created_at DESC
LIMIT 20;
