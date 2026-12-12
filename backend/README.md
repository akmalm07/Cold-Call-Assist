# Go API

## Local development

1. Copy the root `.env.example` to `.env` and fill in local values. The API needs `DATABASE_URL`, `SESSION_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE`, and `FRONTEND_URL`.
2. Start local PostgreSQL from the repository root: `docker compose up -d postgres`.
3. Run `go run ./cmd/migrate` to apply the GORM models. The migration command uses `DATABASE_URL_UNPOOLED` when present, which is the appropriate Neon connection for schema changes.
4. Run `go run ./cmd/api` from this directory. It listens on `:8080` by default.

The GORM models in `internal/model` and `internal/user` are the canonical schema. `cmd/migrate` uses GORM's additive `AutoMigrate`; review breaking schema changes before production releases.

## Layout

- `cmd/api`: process startup, dependency wiring, and graceful shutdown.
- `internal/httpapi`: HTTP routing and request/response handling.
- `internal/store`: persistence interfaces and GORM repositories.
- `internal/user`: user domain types.
- `internal/model`: GORM models for Neon/PostgreSQL tables.
- `cmd/migrate`: the explicit schema-migration command.
