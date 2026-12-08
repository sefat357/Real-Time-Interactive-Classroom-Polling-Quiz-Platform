# 100-Student Concurrency & Latency Benchmark Report

## Benchmark Architecture

The concurrency suite verifies two complementary layers of the Live Classroom Polling & Quiz Platform:

1. **In-Process Race-Checked Burst Test (`internal/ws/benchmark_test.go`)**:
   - `TestConcurrency100StudentsBurst` spins up an `httptest.Server` backed by `ws.Hub` and `ws.NewHandler`, connects 100 concurrent WebSocket student clients, sends `START_QUESTION` from the authenticated host, bursts 100 `SUBMIT_ANSWER` messages within a 500ms window alongside concurrent `QA_SUBMIT` and `QA_UPVOTE` frames, and asserts zero dropped answers, zero errors, sub-second fan-out, and zero data races under `-race`.
   - `Benchmark100StudentsBurst` measures end-to-end 100-student broadcast + answer ACK throughput.

2. **End-to-End Load Test CLI (`cmd/loadtest/main.go`)**:
   - Targets a live running server (default `http://localhost:8080`), bootstraps an instructor/quiz/session (or targets an existing `-pin`), dials 100 concurrent WebSocket students, triggers `START_QUESTION`, bursts 100 `SUBMIT_ANSWER` frames within 500ms plus `QA_SUBMIT` and `QA_UPVOTE` traffic, and reports `p50`, `p95`, `p99`, and `max` latencies.

## How to Run

### 1. Race-Safe Concurrency Test
```powershell
go test -v -race -run TestConcurrency100StudentsBurst ./internal/ws
```

### 2. End-to-End 100-Student Load Test
Start the server in terminal 1:
```powershell
go run ./cmd/server
```
Run the load test in terminal 2:
```powershell
go run ./cmd/loadtest -url=http://localhost:8080 -students=100 -burst-ms=500
```

## Observed Results

> **Status: Pending local terminal execution.**
> This report file was created while shell execution (`powershell`) was unavailable in the agent's `%PATH%`, so no benchmark numbers have been fabricated. Run the commands above and paste the stdout output below.

- **Date**: _Pending_
- **Machine Environment**: _Pending (`GOOS/GOARCH`, Go version, CPU count)_
- **Command**: `go run ./cmd/loadtest -url=http://localhost:8080 -students=100 -burst-ms=500`
- **Connection Success Rate**: _Pending_
- **Join Latency (`p50` / `p95` / `p99` / `max`)**: _Pending_
- **Question Broadcast Fan-out Latency (`p50` / `p95` / `p99` / `max`)**: _Pending_
- **Answer Submission Acceptance Rate**: _Pending_
- **Live Q&A Events**: _Pending_
