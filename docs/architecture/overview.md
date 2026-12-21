---
read_when:
  - changing backend storage, realtime events, auth, or embedded serving
  - updating a database adapter
---

# Architecture Overview

The Go server embeds the Svelte web app and database migrations. It serves
the JSON API, WebSocket endpoint and uploads. SQLite and local files are the
defaults. You can also use PostgreSQL for durable state and R2 for uploads.

The database stores the event log. Clients recover missed events through
`GET /api/realtime/events?after_cursor=...` or reconnect to the WebSocket
with a cursor.

## Layers

- `apps/api/cmd/clickclack` — CLI and single-binary entrypoint. See
  [../cli.md](../cli.md).
- `apps/api/internal/httpapi` — chi router, auth resolution, REST/WS
  handlers, SPA serving.
- `apps/api/internal/store` — backend-facing store contract and domain types
  (`Store` interface in `types.go`).
- `apps/api/internal/store/internal/sqlstore` shares message paging, row decoding
  and JSON export between SQLite and PostgreSQL. Each adapter authorizes the
  conversation before paging and hydrates attachments, threads and reactions.
- `apps/api/internal/store/sqlite` — SQLite implementation, embedded SQL
  migrations, full-text search, backup and JSON export.
- `apps/api/internal/store/postgres` — PostgreSQL implementation, embedded
  migrations, full-text search and JSON export.
- `apps/api/internal/realtime` — in-process workspace event hub (`Hub`).
- `apps/api/internal/config` — flag/env/file resolution.
- `apps/api/internal/webassets` — `go:embed` for the built SPA.
- `apps/web` — Svelte 5 SPA, API-only client behavior.
- `packages/protocol` — OpenAPI contract, source of truth.
- `packages/sdk-ts` — generated OpenAPI types plus framework-neutral
  TypeScript wrapper.

## Storage rules

- SQLite uses `modernc.org/sqlite` with WAL, foreign keys, a five-second busy
  timeout and one connection (`db.SetMaxOpenConns(1)`).
- Transactions stay short. Outbox `events` rows are inserted in the same
  commit as the durable write that produced them, so subscribers can't see a
  message that isn't in the DB.
- IDs are sortable ULID text with semantic prefixes (see
  [../data-model.md](../data-model.md)).
- Postgres lives behind the same store layer as SQLite. API handlers call store
  methods and do not embed dialect-specific SQL.

## Cross-cutting docs

- [../api/overview.md](../api/overview.md) — REST + WS surface.
- [../data-model.md](../data-model.md) — tables, IDs, invariants.
- [../features/realtime.md](../features/realtime.md) — durable vs ephemeral
  events, cursor recovery.
- [../features/auth.md](../features/auth.md) — auth resolution and
  precedence.
