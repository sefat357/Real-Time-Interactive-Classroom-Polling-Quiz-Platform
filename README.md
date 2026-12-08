# Real-Time Interactive Classroom Polling & Quiz Platform

A low-latency, self-hosted classroom polling, live quiz, and Q&A platform built with **Go**, **Gorilla WebSockets**, **SQLite (WAL mode)**, and **dependency-free browser ES modules** (with vendored Chart.js and QRCode.js).

---

## Architecture Overview

- **HTTP & Static Server (`cmd/server/main.go`, `internal/api/`)**
  - Uses Go 1.22+ `http.ServeMux` method/path routing in [internal/api/router.go](internal/api/router.go).
  - Separates instructor and student capabilities with JWT middleware (`internal/auth/`) and strict ownership checks on quizzes, live sessions, answer-key reveals, and CSV/PDF reports.
  - Serves static HTML/CSS/JS directly from `web/` without a frontend bundler.
- **In-Memory Real-Time Room Engine (`internal/ws/`)**
  - `Hub` manages active 6-digit PIN rooms.
  - Each `Room` owns a single event-loop goroutine (`Room.run`) that serializes participant registration, reconnect token reclamation, duplicate nickname rejection, server-authoritative countdown timers, speed-based scoring, live tallies, and Q&A upvoting with zero data races.
  - Answer keys (`is_correct`) are stripped from all student-facing live question payloads and held back until the instructor explicitly toggles post-session reveal (`POST /api/sessions/{id}/reveal`).
- **Asynchronous SQLite Persistence & Reporting (`internal/persistence/`, `internal/db/`, `internal/reports/`)**
  - `persistence.AsyncWorker` buffers room events (`PersistenceSink`) and commits batches to SQLite in WAL mode so disk I/O never stalls the WebSocket event loop.
  - Post-session analytics export to CSV and PDF (`gofpdf`), alongside printable HTML student review reports (`web/js/review-export.js`).

---

## Quick Start

### Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP/WebSocket listening port |
| `DB_PATH` | `./data/classroom.db` | SQLite database file path |
| `JWT_SECRET` | `classroom-dev-secret-key-change-in-production-2026` | HMAC-SHA256 signing secret (override in production) |
| `PUBLIC_BASE_URL` | `http://localhost:<PORT>` | Public origin used in generated join URLs & QR codes |

### Run Locally (Windows PowerShell)

```powershell
# Optional: seed demo instructor, demo students, and 2 ready-to-run quizzes
go run ./cmd/seed

# Start the server
$env:PORT="8080"
go run ./cmd/server
```

### Run Locally (Linux / macOS)

```bash
# Optional: seed demo accounts and quizzes
go run ./cmd/seed

# Start the server
PORT=8080 go run ./cmd/server
```

Open `http://localhost:8080` for the instructor/student portal, or `http://localhost:8080/join` for the mobile PIN join screen.

### Build Binaries

```powershell
# Windows
go build -o bin/server.exe ./cmd/server
go build -o bin/seed.exe ./cmd/seed
go build -o bin/loadtest.exe ./cmd/loadtest
```

```bash
# Linux / macOS
go build -o bin/server ./cmd/server
go build -o bin/seed ./cmd/seed
go build -o bin/loadtest ./cmd/loadtest
```

---

## Demo Seed Accounts (`cmd/seed`)

Running `go run ./cmd/seed` is idempotent and seeds:

- **Instructor:** `instructor@classroom.local` / `Instructor123!`
- **Student 1:** `ayesha@student.local` / `Student123!`
- **Student 2:** `rafiq@student.local` / `Student123!`
- **2 Ready-to-Run Quizzes:**
  1. *Go Concurrency & Real-Time Systems* (5 questions: 4 graded MCQs + 1 live poll, 15s timers)
  2. *HTTP, WebSockets & Classroom Architecture* (4 questions: 3 graded MCQs + 1 live poll, 15s timers)

---

## Cloudflare Tunnel Quick-Start (Share Over LAN / Mobile)

Expose your local classroom server over HTTPS/WSS so students on mobile data can scan the lobby QR code:

1. Start a quick tunnel pointing at port `8080`:
   ```bash
   cloudflared tunnel --url http://localhost:8080
   ```
2. Copy the printed `https://<subdomain>.trycloudflare.com` URL and start the server with `PUBLIC_BASE_URL` set so lobby QR codes and join links match the tunnel origin:
   ```powershell
   $env:PUBLIC_BASE_URL="https://<subdomain>.trycloudflare.com"
   go run ./cmd/server
   ```

---

## Testing & Concurrency Benchmarks

```powershell
# Vet & full race-detector test suite
go vet ./...
go test -race ./...

# Multi-student smoke test against a running session PIN
go run ./scripts/smoke_students.go -pin=123456 -students=15

# 100-student end-to-end concurrency & latency benchmark
go run ./cmd/loadtest -url=http://localhost:8080 -students=100 -burst-ms=500
```

---

## Documentation

- [API & WebSocket Protocol Reference](docs/API.md)
- [100-Student Concurrency & Latency Report](docs/CONCURRENCY_REPORT.md)
