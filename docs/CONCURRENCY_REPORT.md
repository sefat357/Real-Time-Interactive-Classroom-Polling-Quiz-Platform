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

- **Date**: 2026-12-08
- **Machine Environment**: Linux `archsavage`, kernel `7.3.6-arch1-2`, `x86_64` (`linux/amd64`), Go `go1.27.4-X:nodwarf5`, 12 logical CPUs.
- **Command**: `go run ./cmd/loadtest -url=http://localhost:8080 -students=100 -burst-ms=500`
- **Connection Success Rate**: 100/100 (100.0%).
- **Join Latency (`p50` / `p95` / `p99` / `max`)**: 30.109652 ms / 48.476180 ms / 53.491500 ms / 53.799190 ms.
- **Question Broadcast Fan-out Latency (`p50` / `p95` / `p99` / `max`)**: 20.170657 ms / 97.449699 ms / 107.951842 ms / 140.335794 ms.
- **Answer Submission Acceptance Rate**: 100/100 (100.0%); dropped=0, errors=0.
- **Answer ACK Latency (`p50` / `p95` / `p99` / `max`)**: 8.557786 ms / 121.707901 ms / 153.503506 ms / 161.930152 ms.
- **Live Q&A Events**: 10 items created; 18,200 Q&A update frames observed across clients.

Benchmark output summary:
```text
Target URL          : http://localhost:8080 (auto-bootstrapped=true)
Environment         : linux/amd64 | go1.27.4-X:nodwarf5 | CPUs=12
Connections         : 100/100 (100.0%)
Join Latency        : p50=30.109652ms p95=48.47618ms p99=53.4915ms max=53.79919ms
Broadcast Fan-out   : p50=20.170657ms p95=97.449699ms p99=107.951842ms max=140.335794ms
Answer Submissions  : 100/100 accepted (100.0%), dropped=0, errors=0
Answer ACK Latency  : p50=8.557786ms p95=121.707901ms p99=153.503506ms max=161.930152ms
Live Q&A Events     : items=10, qa_updates_observed=18200
```
