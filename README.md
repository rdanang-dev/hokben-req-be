# HokBen Transaction & Audit Backend (`hokben-req-backend`)

Go + Gin RESTful API with Compact HS256 JWT, Redis RBAC cache/revocation/rate-limiting, BOLA/IDOR isolation, `golang-migrate` SQL migrations, OpenAPI/Swagger, and Discord error/slow-query alerts.

---

## 1. Prerequisites

- **Go** `1.26+`
- **PostgreSQL** `16+`
- **Redis** `7+`
- **Optional Dev Tools:** `air` (hot reload), `golang-migrate` CLI

---

## 2. Install Packages & Configure Environment

```bash
cd hokben-req-backend

# Download Go dependencies
go mod download

# Create local .env from template
cp .env.example .env
# Edit .env so DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME and REDIS_HOST/REDIS_PORT match your Postgres & Redis
```

---

## 3. Run Database Migrations (No AutoMigrate)

Schema changes are managed strictly via versioned SQL files in `migrations/`.

```bash
# Run migrations up
make migrate-up

# Or using migrate CLI directly:
migrate -path migrations -database "postgres://hokben:hokben_secret_change_me@localhost:5432/hokben_tx_db?sslmode=disable" up

# Rollback last migration
make migrate-down
```

---

## 4. Run Database Seeder

Seeds 5 role levels (`superadmin`, `tenant_admin`, `approver`, `staff`, `auditor`), 7 demo accounts (password `Demo1234!`), 9 curated HokBen/Tenant B transactions, plus **50,000 high-volume transactions** (`SEED_BULK_COUNT`, configurable) and audit logs:

```bash
# Seed with default 50,000 bulk rows
make seed

# Or customize bulk row count
SEED_BULK_COUNT=50000 go run ./cmd/api --seed-only
```

---

## 5. Run the Server

```bash
# Standard run
make run

# Hot-reload run with Air (configured via .air.toml)
air
```

Endpoints:
- Health: `GET http://localhost:8080/health`
- Swagger UI: `http://localhost:8080/swagger`
- OpenAPI Spec: `http://localhost:8080/swagger.yaml`

---

## 6. Run Tests & Query Benchmark

```bash
# Unit, handler (all 19 endpoints), and OWASP security tests with race detector
make test-race

# Static analysis
go vet ./...

# Run EXPLAIN (ANALYZE, BUFFERS) benchmark on seeded Postgres
psql "$DB_DSN" -f scripts/explain_benchmark.sql
```
