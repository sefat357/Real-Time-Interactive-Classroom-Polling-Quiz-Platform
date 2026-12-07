# Live Quiz Web Project Agent Guidance

## Project Overview

- Go module: `github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform`
- Stack: Go HTTP/WebSocket server, SQLite (`mattn/go-sqlite3`), JWT, Gorilla WebSocket, and dependency-free HTML/ES modules with Chart.js/QR vendor assets.
- Entry point: `cmd/server/main.go`; runtime data defaults to `data/classroom.db` and static files are served from `web/`.
- Key packages: `internal/api`, `internal/auth`, `internal/config`, `internal/db`, `internal/models`, and `internal/ws`.

## Build and Validation

- Run all tests: `go test ./...`
- Run the race suite: `go test -race ./...`
- Run a focused package test: `go test ./internal/api` or `go test ./internal/ws`
- Build: `go build ./...`
- Start locally: `go run ./cmd/server`
- Override runtime settings with `PORT`, `DB_PATH`, `JWT_SECRET`, and `PUBLIC_BASE_URL`.
- Smoke-test many students after creating a PIN: `go run ./scripts/smoke_students.go -pin=123456 -students=15`
- Prefer a fresh temporary SQLite database for tests; `db.InitDB(":memory:")` is supported by the test setup.

## Architecture and Boundaries

- Keep HTTP route registration in `internal/api/router.go`; keep request/response JSON in handlers and `internal/models`.
- Repositories own SQLite SQL and transaction behavior. Handlers should not issue raw SQL.
- Preserve ownership and isolation: quizzes and sessions must only be accessed by their owning instructor. Re-check authorization even when a repository or room already exists.
- `internal/ws` owns live room state. A room is keyed by a six-digit PIN and contains one event loop (`Room.run`) that serializes state mutations.
- `Hub` owns the room registry. `Room` owns in-memory participants, answers, Q&A, timers, and broadcasts.
- SQLite persistence is separate: the `PersistenceSink` interface exists for room events. Implementations must not block the WebSocket event loop.

## WebSocket Conventions

- Use the constants and payload types in `internal/ws/protocol.go`; do not introduce ad hoc envelope formats.
- Never write to a WebSocket connection outside `Client.writePump`. All writes belong in `Client.send` and must be written by `writePump`.
- Keep only `Room.run` as the owner of room mutation and room-owned client map changes. Access shared room snapshots through existing mutex-protected methods.
- Host-only messages must validate both role and room ownership from the authenticated JWT claim.
- Strip correct-answer fields from student-facing question payloads. Reveal keys only in explicit reveal/result events.
- Preserve reconnection behavior by treating `client_id` as a stable participant identity; do not create a second participant for a reconnect.
- Close/send channels carefully: the sender side may be outside `run`; closing `Client.send` must remain on the existing synchronized path.

## Go Conventions

- Use `context.Context` for database and request operations; propagate request context through repository calls.
- Use wrapped errors with package operation context (`fmt.Errorf("failed to ...: %w", err)`), and map known not-found/forbidden errors to HTTP status codes in handlers.
- Return consistent JSON errors through `internal/api/response.go`; validate and trim externally supplied strings before use.
- Go 1.22+ `ServeMux` method and path patterns are intentional. Register exact methods and path parameters in `router.go`.
- Run `gofmt` on changed Go files and `go test -race ./...` for WebSocket or room changes.
- Add tests for authorization, duplicate submissions, room lifecycle, reconnects, invalid payloads, and concurrent operations when touching those areas.

## Frontend Conventions

- Use native browser modules and existing files under `web/js/`; do not introduce a build step without a clear requirement.
- Shared fetch/token behavior belongs in `web/js/api.js`. The host and student views are handled by `host.js`, `dashboard.js`, `quiz-builder.js`, and `join.html`/host markup.
- Use `window.location.origin` for join and WebSocket URLs so LAN or tunnel deployments do not depend on `localhost`.
- Keep Chart.js updates in place rather than recreating canvases. Preserve existing escape/sanitization behavior before injecting server or user text into HTML.
- Student identity may be stored in `sessionStorage`; JWT instructor identity remains in `localStorage` via `api.js` conventions.
- Existing vendor files live in `web/vendor/`; preserve them unless dependencies are explicitly migrated.

## Change Safety

- Do not remove or weaken JWT middleware on instructor APIs or host WebSocket authentication.
- Do not expose `is_correct`, password hashes, or unrelated repository state in public JSON.
- Do not rewrite SQLite migrations as in-place destructive changes; keep `CREATE TABLE IF NOT EXISTS` and additive migrations compatible with existing `data/*.db` files.
- Preserve current status names: `LOBBY`, `QUESTION_ACTIVE`, `QUESTION_REVEAL`, and `COMPLETED`.
- When changing API routes or WebSocket payloads, update handlers, frontend callers, tests, and protocol types together.
- Inspect `git diff` before finishing; existing uncommitted work may belong to an ongoing implementation and must not be reverted or overwritten.

## Documentation

- The project execution plan is at `5_day_project_completion_plan.md`.
- Link details and avoid duplicating evolving API documentation, architecture notes, or protocol schemas here.
