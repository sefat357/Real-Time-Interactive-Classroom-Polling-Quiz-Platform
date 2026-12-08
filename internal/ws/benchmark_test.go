package ws_test

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

type latencySummary struct {
	P50 time.Duration
	P95 time.Duration
	P99 time.Duration
	Max time.Duration
}

func summarizeLatencies(samples []time.Duration) latencySummary {
	if len(samples) == 0 {
		return latencySummary{}
	}
	sorted := make([]time.Duration, len(samples))
	copy(sorted, samples)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	pick := func(pct float64) time.Duration {
		idx := int(math.Ceil((pct/100.0)*float64(len(sorted)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}

	return latencySummary{
		P50: pick(50),
		P95: pick(95),
		P99: pick(99),
		Max: sorted[len(sorted)-1],
	}
}

func TestConcurrency100StudentsBurst(t *testing.T) {
	const (
		totalStudents = 100
		qaSubmitters  = 10
		burstWindow   = 500 * time.Millisecond
	)

	quiz := &models.Quiz{
		ID:           "quiz-bench-100",
		InstructorID: "inst-1",
		Title:        "100-Student Concurrency Burst Quiz",
		Questions: []models.Question{
			{
				ID:           "q-bench-1",
				QuizID:       "quiz-bench-100",
				QuestionText: "Which primitive serializes all room state mutations?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 30,
				Points:       1000,
				OrderIndex:   0,
				Options: []models.Option{
					{ID: "opt-b1", QuestionID: "q-bench-1", OptionText: "Single room event loop", IsCorrect: true, OrderIndex: 0},
					{ID: "opt-b2", QuestionID: "q-bench-1", OptionText: "Unprotected map", IsCorrect: false, OrderIndex: 1},
					{ID: "opt-b3", QuestionID: "q-bench-1", OptionText: "Busy-wait spin", IsCorrect: false, OrderIndex: 2},
					{ID: "opt-b4", QuestionID: "q-bench-1", OptionText: "Global sleep", IsCorrect: false, OrderIndex: 3},
				},
			},
		},
	}

	srv, _, room, _, _, hostToken := setupWSTestServer(t, quiz)
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	hostConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+room.PIN()+"?role=host&token="+hostToken, nil)
	if err != nil {
		t.Fatalf("dial host: %v", err)
	}
	defer hostConn.Close()
	readEnvelopeOfType(t, hostConn, ws.MsgRoomState)

	type studentResult struct {
		joinLatency   time.Duration
		fanoutLatency time.Duration
		ackLatency    time.Duration
		ackAccepted   bool
		errMsg        string
	}

	results := make([]studentResult, totalStudents)
	var connectedCount atomic.Int32
	var ackCount atomic.Int32
	var qaSeen atomic.Int32
	var errCount atomic.Int32

	var joinedWG sync.WaitGroup
	var readyToStartWG sync.WaitGroup
	var doneWG sync.WaitGroup
	joinedWG.Add(totalStudents)
	readyToStartWG.Add(totalStudents)
	doneWG.Add(totalStudents)

	var broadcastAt atomic.Int64

	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}

	for i := 0; i < totalStudents; i++ {
		idx := i
		go func() {
			defer doneWG.Done()

			nick := fmt.Sprintf("Student-%03d", idx+1)
			tok := fmt.Sprintf("bench-tok-%03d", idx+1)
			url := fmt.Sprintf("%s/ws/sessions/%s?role=student&nickname=%s&reconnect_token=%s",
				wsBase, room.PIN(), nick, tok)

			dialStart := time.Now()
			conn, _, dialErr := dialer.Dial(url, nil)
			if dialErr != nil {
				results[idx].errMsg = fmt.Sprintf("dial error: %v", dialErr)
				errCount.Add(1)
				joinedWG.Done()
				readyToStartWG.Done()
				return
			}
			stuDone := make(chan struct{})
			defer close(stuDone)
			defer conn.Close()

			var writeMu sync.Mutex
			sendFrame := func(msgType string, payload any) error {
				var raw json.RawMessage
				if payload != nil {
					b, mErr := json.Marshal(payload)
					if mErr != nil {
						return mErr
					}
					raw = b
				}
				writeMu.Lock()
				defer writeMu.Unlock()
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				return conn.WriteJSON(ws.Envelope{Type: msgType, Payload: raw})
			}

			gotRoomState := false
			upvoted := make(map[string]bool)
			var submitStartedAt time.Time
			var submitMu sync.Mutex

			readySignaled := false
			signalReady := func() {
				if !readySignaled {
					readySignaled = true
					readyToStartWG.Done()
				}
			}

			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			for {
				_, data, rErr := conn.ReadMessage()
				if rErr != nil {
					if !gotRoomState {
						joinedWG.Done()
					}
					signalReady()
					return
				}

				var env ws.Envelope
				if uErr := json.Unmarshal(data, &env); uErr != nil {
					continue
				}

				switch env.Type {
				case ws.MsgRoomState:
					if !gotRoomState {
						gotRoomState = true
						results[idx].joinLatency = time.Since(dialStart)
						connectedCount.Add(1)
						joinedWG.Done()
					}

				case ws.MsgParticipantUpdate:
					var update ws.ParticipantUpdatePayload
					if json.Unmarshal(env.Payload, &update) == nil && update.ParticipantCount == totalStudents {
						signalReady()
					}

				case ws.MsgQuestionStarted:
					bAt := time.Unix(0, broadcastAt.Load())
					if !bAt.IsZero() {
						results[idx].fanoutLatency = time.Since(bAt)
					}
					var qp ws.QuestionStartedPayload
					if err := json.Unmarshal(env.Payload, &qp); err != nil || len(qp.Question.Options) == 0 {
						continue
					}
					chosenOpt := qp.Question.Options[idx%len(qp.Question.Options)].ID
					qID := qp.Question.ID
					delay := time.Duration(idx) * (burstWindow / totalStudents)
					time.AfterFunc(delay, func() {
						select {
						case <-stuDone:
							return
						default:
						}
						submitMu.Lock()
						submitStartedAt = time.Now()
						submitMu.Unlock()
						if sErr := sendFrame(ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
							QuestionID: qID,
							OptionID:   chosenOpt,
						}); sErr != nil {
							errCount.Add(1)
						}
						if idx < qaSubmitters {
							_ = sendFrame(ws.MsgQASubmit, ws.QASubmitPayload{
								Content: fmt.Sprintf("Concurrency check question from %s?", nick),
							})
						}
					})

				case ws.MsgAnswerAck:
					var ack ws.AnswerAckPayload
					if err := json.Unmarshal(env.Payload, &ack); err == nil && ack.Accepted {
						submitMu.Lock()
						if !submitStartedAt.IsZero() {
							results[idx].ackLatency = time.Since(submitStartedAt)
						}
						submitMu.Unlock()
						results[idx].ackAccepted = true
						ackCount.Add(1)
					}

				case ws.MsgQAUpdate:
					var qa ws.QAUpdatePayload
					if err := json.Unmarshal(env.Payload, &qa); err == nil {
						qaSeen.Store(int32(len(qa.Items)))
						if idx >= qaSubmitters && idx < qaSubmitters+25 && len(qa.Items) > 0 {
							target := qa.Items[idx%len(qa.Items)].ID
							if !upvoted[target] {
								upvoted[target] = true
								_ = sendFrame(ws.MsgQAUpvote, ws.QAUpvotePayload{QAID: target})
							}
						}
					}

				case ws.MsgError:
					var ep ws.ErrorPayload
					_ = json.Unmarshal(env.Payload, &ep)
					results[idx].errMsg = ep.Code + ": " + ep.Message
					errCount.Add(1)

				case ws.MsgSessionEnd:
					return
				}
			}
		}()
	}

	joinedWG.Wait()
	readyToStartWG.Wait()

	if got := connectedCount.Load(); got != totalStudents {
		t.Fatalf("expected %d/100 connected students, got %d (errors=%d)", totalStudents, got, errCount.Load())
	}

	broadcastAt.Store(time.Now().UnixNano())
	writeEnvelope(t, hostConn, ws.MsgStartQuestion, nil)

	// Wait until all 100 ACKs arrive and Q&A items are processed.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ackCount.Load() == totalStudents && qaSeen.Load() == qaSubmitters {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	if got := ackCount.Load(); got != totalStudents {
		t.Fatalf("expected %d/100 accepted answer ACKs, got %d", totalStudents, got)
	}
	if got := errCount.Load(); got != 0 {
		t.Fatalf("expected 0 protocol/ws errors, got %d", got)
	}

	writeEnvelope(t, hostConn, ws.MsgEndSession, nil)
	endEnv := readEnvelopeOfType(t, hostConn, ws.MsgSessionEnd)
	var endPayload ws.SessionEndPayload
	if err := json.Unmarshal(endEnv.Payload, &endPayload); err != nil {
		t.Fatalf("unmarshal SESSION_END: %v", err)
	}
	if len(endPayload.Leaderboard) != totalStudents {
		t.Fatalf("expected %d leaderboard entries, got %d", totalStudents, len(endPayload.Leaderboard))
	}

	doneWG.Wait()

	joinLatencies := make([]time.Duration, 0, totalStudents)
	fanoutLatencies := make([]time.Duration, 0, totalStudents)
	ackLatencies := make([]time.Duration, 0, totalStudents)
	for _, r := range results {
		joinLatencies = append(joinLatencies, r.joinLatency)
		fanoutLatencies = append(fanoutLatencies, r.fanoutLatency)
		ackLatencies = append(ackLatencies, r.ackLatency)
	}

	joinStats := summarizeLatencies(joinLatencies)
	fanoutStats := summarizeLatencies(fanoutLatencies)
	ackStats := summarizeLatencies(ackLatencies)

	if fanoutStats.Max >= time.Second {
		t.Fatalf("expected sub-second broadcast fan-out, got max=%v", fanoutStats.Max)
	}

	t.Logf("100-Student Burst Metrics: connected=%d/%d acks=%d/%d qa_items=%d",
		connectedCount.Load(), totalStudents, ackCount.Load(), totalStudents, len(endPayload.QAItems))
	t.Logf("Join latency: p50=%v p95=%v p99=%v max=%v",
		joinStats.P50, joinStats.P95, joinStats.P99, joinStats.Max)
	t.Logf("Broadcast fan-out latency: p50=%v p95=%v p99=%v max=%v",
		fanoutStats.P50, fanoutStats.P95, fanoutStats.P99, fanoutStats.Max)
	t.Logf("Answer ACK latency: p50=%v p95=%v p99=%v max=%v",
		ackStats.P50, ackStats.P95, ackStats.P99, ackStats.Max)
}

func Benchmark100StudentsBurst(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		quiz := newTestQuiz()
		srv, hub, room, _, _, hostToken := setupWSTestServer(b, quiz)
		wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

		hostConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+room.PIN()+"?role=host&token="+hostToken, nil)
		if err != nil {
			b.Fatalf("dial host: %v", err)
		}

		const n = 100
		var joined sync.WaitGroup
		var acked sync.WaitGroup
		joined.Add(n)
		acked.Add(n)

		conns := make([]*websocket.Conn, n)
		for s := 0; s < n; s++ {
			idx := s
			url := fmt.Sprintf("%s/ws/sessions/%s?role=student&nickname=Bench-%03d&reconnect_token=b-%03d",
				wsBase, room.PIN(), idx+1, idx+1)
			c, _, err := websocket.DefaultDialer.Dial(url, nil)
			if err != nil {
				b.Fatalf("dial student %d: %v", idx, err)
			}
			conns[idx] = c
			go func(conn *websocket.Conn, id int) {
				for {
					_, raw, rErr := conn.ReadMessage()
					if rErr != nil {
						return
					}
					var env ws.Envelope
					if json.Unmarshal(raw, &env) != nil {
						continue
					}
					switch env.Type {
					case ws.MsgRoomState:
						joined.Done()
					case ws.MsgQuestionStarted:
						var qp ws.QuestionStartedPayload
						if json.Unmarshal(env.Payload, &qp) == nil && len(qp.Question.Options) > 0 {
							p, _ := json.Marshal(ws.SubmitAnswerPayload{
								QuestionID: qp.Question.ID,
								OptionID:   qp.Question.Options[id%len(qp.Question.Options)].ID,
							})
							_ = conn.WriteJSON(ws.Envelope{Type: ws.MsgSubmitAnswer, Payload: p})
						}
					case ws.MsgAnswerAck:
						acked.Done()
					}
				}
			}(c, idx)
		}

		joined.Wait()
		b.StartTimer()
		_ = hostConn.WriteJSON(ws.Envelope{Type: ws.MsgStartQuestion})
		acked.Wait()
		b.StopTimer()

		_ = hostConn.WriteJSON(ws.Envelope{Type: ws.MsgEndSession})
		_ = hostConn.Close()
		for _, c := range conns {
			_ = c.Close()
		}
		_ = hub.Shutdown(b.Context())
		srv.Close()
	}
}
