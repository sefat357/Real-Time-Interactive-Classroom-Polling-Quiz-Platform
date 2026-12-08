package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

type latencyStats struct {
	Count int
	P50   time.Duration
	P95   time.Duration
	P99   time.Duration
	Max   time.Duration
}

func computeStats(samples []time.Duration) latencyStats {
	if len(samples) == 0 {
		return latencyStats{}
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

	return latencyStats{
		Count: len(sorted),
		P50:   pick(50),
		P95:   pick(95),
		P99:   pick(99),
		Max:   sorted[len(sorted)-1],
	}
}

func doJSON(client *http.Client, method, endpoint, token string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s returned %d: %s", method, endpoint, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

func bootstrapSession(baseURL string) (pin string, hostToken string, err error) {
	httpClient := &http.Client{Timeout: 10 * time.Second}
	email := fmt.Sprintf("loadtest-%d@classroom.local", time.Now().UnixNano())

	var authRes models.AuthResponse
	err = doJSON(httpClient, http.MethodPost, baseURL+"/api/auth/register", "", models.RegisterRequest{
		Name:     "LoadTest Instructor",
		Email:    email,
		Password: "LoadTestPassword123!",
		Role:     models.RoleInstructor,
	}, &authRes)
	if err != nil {
		return "", "", fmt.Errorf("register loadtest instructor: %w", err)
	}

	var quiz models.Quiz
	err = doJSON(httpClient, http.MethodPost, baseURL+"/api/quizzes", authRes.Token, models.CreateQuizRequest{
		Title:       "100-Student Load Test Quiz",
		Description: "Automated burst concurrency benchmark",
		Questions: []models.CreateQuestionRequest{
			{
				QuestionText: "Load test: which transport delivers live tallies?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 30,
				Points:       1000,
				Options: []models.CreateOptionRequest{
					{OptionText: "WebSocket", IsCorrect: true},
					{OptionText: "FTP", IsCorrect: false},
					{OptionText: "SMTP", IsCorrect: false},
					{OptionText: "SNMP", IsCorrect: false},
				},
			},
		},
	}, &quiz)
	if err != nil {
		return "", "", fmt.Errorf("create loadtest quiz: %w", err)
	}

	var sess models.CreateSessionResponse
	err = doJSON(httpClient, http.MethodPost, baseURL+"/api/sessions", authRes.Token, models.CreateSessionRequest{
		QuizID: quiz.ID,
	}, &sess)
	if err != nil {
		return "", "", fmt.Errorf("create loadtest session: %w", err)
	}
	return sess.PIN, authRes.Token, nil
}

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "Target server base URL")
	pinFlag := flag.String("pin", "", "Existing 6-digit PIN (if empty, auto-creates a session)")
	hostTokenFlag := flag.String("host-token", "", "Instructor JWT for existing PIN (optional)")
	students := flag.Int("students", 100, "Number of concurrent simulated students")
	burstMS := flag.Int("burst-ms", 500, "Answer submission burst window in milliseconds")
	qaSubmitters := flag.Int("qa-submit", 10, "Number of students submitting Q&A questions")
	qaUpvoters := flag.Int("qa-upvote", 30, "Number of students upvoting Q&A items")
	flag.Parse()

	cleanBase := strings.TrimRight(strings.TrimSpace(*baseURL), "/")
	u, err := url.Parse(cleanBase)
	if err != nil {
		log.Fatalf("invalid -url: %v", err)
	}
	wsScheme := "ws"
	if u.Scheme == "https" {
		wsScheme = "wss"
	}

	pin := strings.TrimSpace(*pinFlag)
	hostToken := strings.TrimSpace(*hostTokenFlag)
	autoBootstrapped := false

	if pin == "" {
		var bErr error
		pin, hostToken, bErr = bootstrapSession(cleanBase)
		if bErr != nil {
			log.Fatalf("bootstrap session failed: %v", bErr)
		}
		autoBootstrapped = true
	}

	var hostConn *websocket.Conn
	if hostToken != "" {
		hostWSURL := fmt.Sprintf("%s://%s/ws/sessions/%s?role=host&token=%s",
			wsScheme, u.Host, url.PathEscape(pin), url.QueryEscape(hostToken))
		hc, _, dErr := websocket.DefaultDialer.Dial(hostWSURL, nil)
		if dErr != nil {
			log.Fatalf("host ws dial failed: %v", dErr)
		}
		hostConn = hc
		defer hostConn.Close()

		// Consume initial ROOM_STATE on host connection
		_ = hostConn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, _, _ = hostConn.ReadMessage()
		_ = hostConn.SetReadDeadline(time.Time{})
	}

	type studentMetrics struct {
		joinLatency   time.Duration
		fanoutLatency time.Duration
		ackLatency    time.Duration
		connected     bool
		ackAccepted   bool
		errMsg        string
	}

	metrics := make([]studentMetrics, *students)
	var connectedCount atomic.Int32
	var ackCount atomic.Int32
	var qaUpdates atomic.Int32
	var qaMaxItems atomic.Int32
	var errCount atomic.Int32
	var broadcastUnixNano atomic.Int64

	var joinWG sync.WaitGroup
	var loopWG sync.WaitGroup
	joinWG.Add(*students)
	loopWG.Add(*students)

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	burstWindow := time.Duration(*burstMS) * time.Millisecond

	for i := 0; i < *students; i++ {
		idx := i
		go func() {
			defer loopWG.Done()
			nick := fmt.Sprintf("LoadStu-%03d", idx+1)
			tok := fmt.Sprintf("load-%d-%03d", time.Now().UnixNano(), idx+1)
			wsURL := fmt.Sprintf("%s://%s/ws/sessions/%s?role=student&nickname=%s&reconnect_token=%s",
				wsScheme, u.Host, url.PathEscape(pin), url.QueryEscape(nick), url.QueryEscape(tok))

			dialStart := time.Now()
			conn, _, dErr := dialer.Dial(wsURL, nil)
			if dErr != nil {
				metrics[idx].errMsg = dErr.Error()
				errCount.Add(1)
				joinWG.Done()
				return
			}
			stuStop := make(chan struct{})
			defer close(stuStop)
			defer conn.Close()

			var writeMu sync.Mutex
			sendJSON := func(msgType string, payload any) error {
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
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				return conn.WriteJSON(ws.Envelope{Type: msgType, Payload: raw})
			}

			gotJoin := false
			var submitMu sync.Mutex
			var submitSentAt time.Time
			upvoted := make(map[string]bool)

			_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
			for {
				_, raw, rErr := conn.ReadMessage()
				if rErr != nil {
					if !gotJoin {
						joinWG.Done()
					}
					return
				}
				var env ws.Envelope
				if json.Unmarshal(raw, &env) != nil {
					continue
				}

				switch env.Type {
				case ws.MsgRoomState:
					if !gotJoin {
						gotJoin = true
						metrics[idx].connected = true
						metrics[idx].joinLatency = time.Since(dialStart)
						connectedCount.Add(1)
						joinWG.Done()
					}

				case ws.MsgQuestionStarted:
					bAt := time.Unix(0, broadcastUnixNano.Load())
					if !bAt.IsZero() {
						metrics[idx].fanoutLatency = time.Since(bAt)
					}
					var qp ws.QuestionStartedPayload
					if json.Unmarshal(env.Payload, &qp) != nil || len(qp.Question.Options) == 0 {
						continue
					}
					optID := qp.Question.Options[idx%len(qp.Question.Options)].ID
					qID := qp.Question.ID
					delay := time.Duration(0)
					if *students > 1 && burstWindow > 0 {
						delay = time.Duration(idx) * (burstWindow / time.Duration(*students))
					}
					time.AfterFunc(delay, func() {
						select {
						case <-stuStop:
							return
						default:
						}
						submitMu.Lock()
						submitSentAt = time.Now()
						submitMu.Unlock()
						if sErr := sendJSON(ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
							QuestionID: qID,
							OptionID:   optID,
						}); sErr != nil {
							errCount.Add(1)
						}
						if idx < *qaSubmitters {
							_ = sendJSON(ws.MsgQASubmit, ws.QASubmitPayload{
								Content: fmt.Sprintf("Load test Q&A from %s", nick),
							})
						}
					})

				case ws.MsgAnswerAck:
					var ack ws.AnswerAckPayload
					if json.Unmarshal(env.Payload, &ack) == nil && ack.Accepted {
						submitMu.Lock()
						if !submitSentAt.IsZero() {
							metrics[idx].ackLatency = time.Since(submitSentAt)
						}
						submitMu.Unlock()
						metrics[idx].ackAccepted = true
						ackCount.Add(1)
					}

				case ws.MsgQAUpdate:
					qaUpdates.Add(1)
					var qa ws.QAUpdatePayload
					if json.Unmarshal(env.Payload, &qa) == nil {
						for {
							prev := qaMaxItems.Load()
							if int32(len(qa.Items)) <= prev || qaMaxItems.CompareAndSwap(prev, int32(len(qa.Items))) {
								break
							}
						}
						if idx >= *qaSubmitters && idx < *qaSubmitters+*qaUpvoters && len(qa.Items) > 0 {
							targetID := qa.Items[idx%len(qa.Items)].ID
							if !upvoted[targetID] {
								upvoted[targetID] = true
								_ = sendJSON(ws.MsgQAUpvote, ws.QAUpvotePayload{QAID: targetID})
							}
						}
					}

				case ws.MsgError:
					var ep ws.ErrorPayload
					_ = json.Unmarshal(env.Payload, &ep)
					metrics[idx].errMsg = ep.Code + ": " + ep.Message
					errCount.Add(1)

				case ws.MsgSessionEnd:
					return
				}
			}
		}()
	}

	joinWG.Wait()
	if hostConn != nil {
		broadcastUnixNano.Store(time.Now().UnixNano())
		if err := hostConn.WriteJSON(ws.Envelope{Type: ws.MsgStartQuestion}); err != nil {
			log.Fatalf("host START_QUESTION failed: %v", err)
		}
	} else {
		log.Printf("Joined %d/%d students to PIN %s. Waiting for external host to start & end question...", connectedCount.Load(), *students, pin)
	}

	waitDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(waitDeadline) {
		if ackCount.Load() >= connectedCount.Load() && qaMaxItems.Load() >= int32(*qaSubmitters) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Allow upvote broadcasts to settle briefly before closing the session.
	time.Sleep(250 * time.Millisecond)
	if hostConn != nil {
		_ = hostConn.WriteJSON(ws.Envelope{Type: ws.MsgEndSession})
	}
	loopWG.Wait()

	joinLat := make([]time.Duration, 0, *students)
	fanoutLat := make([]time.Duration, 0, *students)
	ackLat := make([]time.Duration, 0, *students)
	for _, m := range metrics {
		if m.connected {
			joinLat = append(joinLat, m.joinLatency)
		}
		if m.fanoutLatency > 0 {
			fanoutLat = append(fanoutLat, m.fanoutLatency)
		}
		if m.ackAccepted {
			ackLat = append(ackLat, m.ackLatency)
		}
	}

	joinStats := computeStats(joinLat)
	fanoutStats := computeStats(fanoutLat)
	ackStats := computeStats(ackLat)

	connRate := 100.0 * float64(connectedCount.Load()) / float64(*students)
	ackRate := 100.0 * float64(ackCount.Load()) / float64(*students)
	dropped := *students - int(ackCount.Load())

	fmt.Println("=== Live Quiz 100-Student Concurrency & Latency Report ===")
	fmt.Printf("Target URL          : %s (auto-bootstrapped=%v, pin=%s)\n", cleanBase, autoBootstrapped, pin)
	fmt.Printf("Environment         : %s/%s | %s | CPUs=%d\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.NumCPU())
	fmt.Printf("Connections         : %d/%d (%.1f%%)\n", connectedCount.Load(), *students, connRate)
	fmt.Printf("Join Latency        : p50=%v p95=%v p99=%v max=%v\n", joinStats.P50, joinStats.P95, joinStats.P99, joinStats.Max)
	if fanoutStats.Count > 0 {
		fmt.Printf("Broadcast Fan-out   : p50=%v p95=%v p99=%v max=%v\n", fanoutStats.P50, fanoutStats.P95, fanoutStats.P99, fanoutStats.Max)
	} else {
		fmt.Println("Broadcast Fan-out   : n/a (external host mode without -host-token)")
	}
	fmt.Printf("Answer Submissions  : %d/%d accepted (%.1f%%), dropped=%d, errors=%d\n",
		ackCount.Load(), *students, ackRate, dropped, errCount.Load())
	fmt.Printf("Answer ACK Latency  : p50=%v p95=%v p99=%v max=%v\n", ackStats.P50, ackStats.P95, ackStats.P99, ackStats.Max)
	fmt.Printf("Live Q&A Events     : items=%d, qa_updates_observed=%d\n", qaMaxItems.Load(), qaUpdates.Load())

	if int(connectedCount.Load()) != *students || int(ackCount.Load()) != *students || errCount.Load() != 0 {
		os.Exit(1)
	}
}
