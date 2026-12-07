package ws_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

type recordingSink struct {
	mu           sync.Mutex
	participants []models.Participant
	responses    []models.Response
	qaEvents     []models.QAQuestion
	ended        []ws.SessionEndSummary
}

func (s *recordingSink) OnParticipantJoin(p models.Participant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.participants = append(s.participants, p)
}

func (s *recordingSink) OnResponse(resp models.Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses = append(s.responses, resp)
}

func (s *recordingSink) OnQAEvent(qa models.QAQuestion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.qaEvents = append(s.qaEvents, qa)
}

func (s *recordingSink) OnSessionEnd(summary ws.SessionEndSummary) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = append(s.ended, summary)
}

type testWSClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
	events  chan ws.Envelope
	done    chan struct{}
}

func dialWS(t *testing.T, url string) *testWSClient {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("failed to dial %s (status=%d): %v", url, status, err)
	}

	c := &testWSClient{
		conn:   conn,
		events: make(chan ws.Envelope, 512),
		done:   make(chan struct{}),
	}

	go func() {
		defer close(c.done)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env ws.Envelope
			if err := json.Unmarshal(data, &env); err == nil {
				select {
				case c.events <- env:
				default:
				}
			}
		}
	}()

	return c
}

func (c *testWSClient) send(t *testing.T, msgType string, payload any) {
	t.Helper()
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		raw = b
	}
	env := ws.Envelope{Type: msgType, Payload: raw}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.WriteJSON(env); err != nil {
		t.Fatalf("write json %s: %v", msgType, err)
	}
}

func (c *testWSClient) waitForType(t *testing.T, msgType string, timeout time.Duration) ws.Envelope {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case env := <-c.events:
			if env.Type == msgType {
				return env
			}
		case <-c.done:
			t.Fatalf("connection closed while waiting for %s", msgType)
		case <-deadline:
			t.Fatalf("timed out waiting for message type %s", msgType)
		}
	}
}

func (c *testWSClient) waitUntil(t *testing.T, timeout time.Duration, pred func(ws.Envelope) bool) ws.Envelope {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case env := <-c.events:
			if pred(env) {
				return env
			}
		case <-c.done:
			t.Fatalf("connection closed while waiting for predicate")
		case <-deadline:
			t.Fatalf("timed out waiting for predicate")
		}
	}
}

func (c *testWSClient) close() {
	_ = c.conn.Close()
	<-c.done
}

func setupWSTestServer(t *testing.T, quiz *models.Quiz) (*httptest.Server, *ws.Hub, *ws.Room, *auth.TokenService, *recordingSink, string) {
	t.Helper()
	sink := &recordingSink{}
	hub := ws.NewHub(sink)
	tokenSvc := auth.NewTokenService("ws-test-secret-key-2026")
	wsHandler := ws.NewHandler(hub, tokenSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/sessions/{pin}", wsHandler.ServeWS)
	srv := httptest.NewServer(mux)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
		srv.Close()
	})

	hostUser := &models.User{
		ID:    quiz.InstructorID,
		Name:  "Prof. Concurrency",
		Email: "prof@sust.edu",
	}
	hostToken, err := tokenSvc.GenerateToken(hostUser)
	if err != nil {
		t.Fatalf("generate host token: %v", err)
	}

	room, err := hub.CreateRoom(uuid.NewString(), quiz, quiz.InstructorID)
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	return srv, hub, room, tokenSvc, sink, hostToken
}

func makeSampleQuiz(instructorID string, timeLimitSec int) *models.Quiz {
	q1ID := uuid.NewString()
	q2ID := uuid.NewString()
	return &models.Quiz{
		ID:           uuid.NewString(),
		InstructorID: instructorID,
		Title:        "Go Concurrency Live Quiz",
		Questions: []models.Question{
			{
				ID:           q1ID,
				QuestionText: "Which construct serializes Room state mutations?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: timeLimitSec,
				Points:       1000,
				OrderIndex:   0,
				Options: []models.Option{
					{ID: uuid.NewString(), QuestionID: q1ID, OptionText: "Channels & single event loop", IsCorrect: true, OrderIndex: 0},
					{ID: uuid.NewString(), QuestionID: q1ID, OptionText: "Global unsynchronized map", IsCorrect: false, OrderIndex: 1},
					{ID: uuid.NewString(), QuestionID: q1ID, OptionText: "Busy sleep loop", IsCorrect: false, OrderIndex: 2},
				},
			},
			{
				ID:           q2ID,
				QuestionText: "What does time.Ticker provide?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: timeLimitSec,
				Points:       1000,
				OrderIndex:   1,
				Options: []models.Option{
					{ID: uuid.NewString(), QuestionID: q2ID, OptionText: "Server-authoritative periodic ticks", IsCorrect: true, OrderIndex: 0},
					{ID: uuid.NewString(), QuestionID: q2ID, OptionText: "Client DOM animations", IsCorrect: false, OrderIndex: 1},
				},
			},
		},
	}
}

func wsURL(srv *httptest.Server, path string) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + path
}

func TestHighConcurrency60StudentsAndQA(t *testing.T) {
	const numStudents = 60
	instructorID := uuid.NewString()
	quiz := makeSampleQuiz(instructorID, 15)
	srv, _, room, _, sink, hostToken := setupWSTestServer(t, quiz)

	// Connect Host
	host := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=host&token=%s", room.PIN(), hostToken)))
	defer host.close()

	hostStateEnv := host.waitForType(t, ws.MsgRoomState, 3*time.Second)
	var hostState ws.RoomStatePayload
	if err := json.Unmarshal(hostStateEnv.Payload, &hostState); err != nil {
		t.Fatalf("unmarshal host room state: %v", err)
	}
	if hostState.Role != ws.RoleHost || hostState.Status != ws.StatusLobby {
		t.Fatalf("unexpected host initial state: %+v", hostState)
	}

	// Connect 60 concurrent students
	students := make([]*testWSClient, numStudents)
	var joinWG sync.WaitGroup
	joinWG.Add(numStudents)
	for i := 0; i < numStudents; i++ {
		i := i
		go func() {
			defer joinWG.Done()
			url := wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Student-%02d&client_id=stu-%02d", room.PIN(), i, i))
			c := dialWS(t, url)
			c.waitForType(t, ws.MsgRoomState, 5*time.Second)
			students[i] = c
		}()
	}
	joinWG.Wait()
	defer func() {
		for _, s := range students {
			if s != nil {
				s.close()
			}
		}
	}()

	// Wait for host to observe all 60 connected participants
	host.waitUntil(t, 5*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgParticipantUpdate {
			return false
		}
		var pu ws.ParticipantUpdatePayload
		_ = json.Unmarshal(env.Payload, &pu)
		return pu.ParticipantCount == numStudents
	})

	// Submit one Q&A question from student 0 so all 60 can upvote it concurrently
	students[0].send(t, ws.MsgQASubmit, ws.QASubmitPayload{Content: "Will channels prevent race conditions?"})
	qaEnv := host.waitForType(t, ws.MsgQAUpdate, 3*time.Second)
	var qaPayload ws.QAUpdatePayload
	if err := json.Unmarshal(qaEnv.Payload, &qaPayload); err != nil || len(qaPayload.Items) != 1 {
		t.Fatalf("expected 1 Q&A item, err=%v items=%d", err, len(qaPayload.Items))
	}
	qaID := qaPayload.Items[0].ID

	// Host starts Question 1
	host.send(t, ws.MsgStartQuestion, nil)
	startedEnv := host.waitForType(t, ws.MsgQuestionStarted, 3*time.Second)

	// Verify is_correct is stripped from QUESTION_STARTED payload
	if strings.Contains(string(startedEnv.Payload), "is_correct") || strings.Contains(string(startedEnv.Payload), "correct_index") || strings.Contains(string(startedEnv.Payload), "question_scores") {
		t.Fatalf("QUESTION_STARTED payload leaked answer feedback: %s", string(startedEnv.Payload))
	}
	var qStarted ws.QuestionStartedPayload
	_ = json.Unmarshal(startedEnv.Payload, &qStarted)
	// Wait for all students to receive QUESTION_STARTED
	var qWaitWG sync.WaitGroup
	qWaitWG.Add(numStudents)
	for i := 0; i < numStudents; i++ {
		i := i
		go func() {
			defer qWaitWG.Done()
			students[i].waitForType(t, ws.MsgQuestionStarted, 5*time.Second)
		}()
	}
	qWaitWG.Wait()

	// Simultaneously burst 60 SUBMIT_ANSWER + 60 QA_UPVOTE messages
	correctOptID := quiz.Questions[0].Options[0].ID
	wrongOptID := quiz.Questions[0].Options[1].ID

	startGate := make(chan struct{})
	var burstWG sync.WaitGroup
	burstWG.Add(numStudents)
	for i := 0; i < numStudents; i++ {
		i := i
		go func() {
			defer burstWG.Done()
			<-startGate

			chosenOpt := correctOptID
			if i%3 == 0 { // i = 0,3,6,...,57 => 20 wrong, 40 correct
				chosenOpt = wrongOptID
			}
			students[i].send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
				QuestionID: qStarted.Question.ID,
				OptionID:   chosenOpt,
			})
			students[i].send(t, ws.MsgQAUpvote, ws.QAUpvotePayload{QAID: qaID})

			students[i].waitForType(t, ws.MsgAnswerAck, 5*time.Second)
		}()
	}
	close(startGate)
	burstWG.Wait()

	// Wait until host observes 60 total responses and 60 upvotes
	host.waitUntil(t, 5*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgTallyUpdate {
			return false
		}
		var tu ws.TallyUpdatePayload
		_ = json.Unmarshal(env.Payload, &tu)
		return tu.TotalResponses == numStudents
	})
	host.waitUntil(t, 5*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgQAUpdate {
			return false
		}
		var qa ws.QAUpdatePayload
		_ = json.Unmarshal(env.Payload, &qa)
		return len(qa.Items) == 1 && qa.Items[0].Upvotes == numStudents
	})

	// Verify idempotent upvote toggle: 10 students toggle again -> upvotes drop to 50
	for i := 0; i < 10; i++ {
		students[i].send(t, ws.MsgQAUpvote, ws.QAUpvotePayload{QAID: qaID})
	}
	host.waitUntil(t, 5*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgQAUpdate {
			return false
		}
		var qa ws.QAUpdatePayload
		_ = json.Unmarshal(env.Payload, &qa)
		return len(qa.Items) == 1 && qa.Items[0].Upvotes == numStudents-10
	})

	// Closing Question 1 reports only response totals and tallies, never correctness.
	host.send(t, ws.MsgCloseQuestion, nil)
	closedEnv := host.waitForType(t, ws.MsgQuestionClosed, 3*time.Second)
	if strings.Contains(string(closedEnv.Payload), "correct_option_id") || strings.Contains(string(closedEnv.Payload), "correct_index") || strings.Contains(string(closedEnv.Payload), "question_scores") {
		t.Fatalf("QUESTION_CLOSED leaked correctness data: %s", closedEnv.Payload)
	}
	var closed ws.QuestionClosedPayload
	if err := json.Unmarshal(closedEnv.Payload, &closed); err != nil {
		t.Fatalf("unmarshal question closed payload: %v", err)
	}
	if closed.TotalResponses != numStudents || closed.Tallies[correctOptID] != 40 || closed.Tallies[wrongOptID] != 20 {
		t.Fatalf("unexpected closed-question counts: %+v", closed)
	}

	// The final podium is still broadcast only after the host ends the session.
	host.send(t, ws.MsgEndSession, nil)
	endEnv := host.waitForType(t, ws.MsgSessionEnd, 3*time.Second)
	var endPayload ws.SessionEndPayload
	_ = json.Unmarshal(endEnv.Payload, &endPayload)
	if len(endPayload.Leaderboard) != numStudents {
		t.Fatalf("expected %d entries in SESSION_END leaderboard, got %d", numStudents, len(endPayload.Leaderboard))
	}

	// Verify scoring bounds and descending rank order
	correctScored := 0
	zeroScored := 0
	for idx, entry := range endPayload.Leaderboard {
		if entry.Rank != idx+1 {
			t.Fatalf("expected rank %d, got %d", idx+1, entry.Rank)
		}
		if idx > 0 && endPayload.Leaderboard[idx-1].Score < entry.Score {
			t.Fatalf("leaderboard not sorted descending at index %d", idx)
		}
		if entry.Score > 0 {
			if entry.Score < 500 || entry.Score > 1000 {
				t.Fatalf("speed-weighted score %d out of [500, 1000] range", entry.Score)
			}
			correctScored++
		} else {
			zeroScored++
		}
	}
	if correctScored != 40 || zeroScored != 20 {
		t.Fatalf("expected 40 positive scores and 20 zero scores, got %d / %d", correctScored, zeroScored)
	}

	// Verify PersistenceSink recorded all 60 responses
	sink.mu.Lock()
	respCount := len(sink.responses)
	sink.mu.Unlock()
	if respCount != numStudents {
		t.Fatalf("expected sink to record %d responses, got %d", numStudents, respCount)
	}

	sink.mu.Lock()
	endedCount := len(sink.ended)
	sink.mu.Unlock()
	if endedCount != 1 {
		t.Fatalf("expected 1 OnSessionEnd call, got %d", endedCount)
	}
}

func TestDuplicateAndPostExpiryRejection(t *testing.T) {
	instructorID := uuid.NewString()
	quiz := makeSampleQuiz(instructorID, 15)
	srv, _, room, _, _, hostToken := setupWSTestServer(t, quiz)

	host := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=host&token=%s", room.PIN(), hostToken)))
	defer host.close()
	host.waitForType(t, ws.MsgRoomState, 2*time.Second)

	stu := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Alice&client_id=alice-1", room.PIN())))
	defer stu.close()
	stu.waitForType(t, ws.MsgRoomState, 2*time.Second)

	// 1. Submitting in LOBBY rejected
	stu.send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	errEnv := stu.waitForType(t, ws.MsgError, 2*time.Second)
	var errPayload ws.ErrorPayload
	_ = json.Unmarshal(errEnv.Payload, &errPayload)
	if errPayload.Code != "QUESTION_NOT_ACTIVE" {
		t.Fatalf("expected QUESTION_NOT_ACTIVE in LOBBY, got %+v", errPayload)
	}

	// 2. Start Question 1 -> first submission succeeds, duplicate rejected
	host.send(t, ws.MsgStartQuestion, nil)
	stu.waitForType(t, ws.MsgQuestionStarted, 2*time.Second)

	stu.send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	stu.waitForType(t, ws.MsgAnswerAck, 2*time.Second)

	stu.send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[1].ID,
	})
	dupErrEnv := stu.waitForType(t, ws.MsgError, 2*time.Second)
	_ = json.Unmarshal(dupErrEnv.Payload, &errPayload)
	if errPayload.Code != "ALREADY_ANSWERED" {
		t.Fatalf("expected ALREADY_ANSWERED on duplicate submission, got %+v", errPayload)
	}

	// 3. Close Question -> post-close submission rejected
	host.send(t, ws.MsgRevealQuestion, nil)
	stu.waitForType(t, ws.MsgQuestionClosed, 2*time.Second)

	stu.send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	postErrEnv := stu.waitForType(t, ws.MsgError, 2*time.Second)
	_ = json.Unmarshal(postErrEnv.Payload, &errPayload)
	if errPayload.Code != "QUESTION_NOT_ACTIVE" {
		t.Fatalf("expected QUESTION_NOT_ACTIVE after reveal, got %+v", errPayload)
	}
}

func TestAutoTickerRevealAndUnauthorizedCommands(t *testing.T) {
	instructorID := uuid.NewString()
	quiz := makeSampleQuiz(instructorID, 2) // 2 second timer
	srv, _, room, _, _, hostToken := setupWSTestServer(t, quiz)
	room.SetTickInterval(60 * time.Millisecond)

	host := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=host&token=%s", room.PIN(), hostToken)))
	defer host.close()
	host.waitForType(t, ws.MsgRoomState, 2*time.Second)

	stu := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Bob&client_id=bob-1", room.PIN())))
	defer stu.close()
	stu.waitForType(t, ws.MsgRoomState, 2*time.Second)

	// Student attempts unauthorized host commands
	for _, cmd := range []string{ws.MsgStartQuestion, ws.MsgRevealQuestion, ws.MsgNextQuestion, ws.MsgEndSession} {
		stu.send(t, cmd, nil)
		errEnv := stu.waitForType(t, ws.MsgError, 2*time.Second)
		var ep ws.ErrorPayload
		_ = json.Unmarshal(errEnv.Payload, &ep)
		if ep.Code != "UNAUTHORIZED" {
			t.Fatalf("expected UNAUTHORIZED for student sending %s, got %+v", cmd, ep)
		}
	}

	// Host starts question; server ticker should tick down 2 -> 1 -> 0 and close without revealing.
	host.send(t, ws.MsgStartQuestion, nil)
	stu.waitForType(t, ws.MsgQuestionStarted, 2*time.Second)

	tick1Env := stu.waitForType(t, ws.MsgTimerTick, 2*time.Second)
	var tick1 ws.TimerTickPayload
	_ = json.Unmarshal(tick1Env.Payload, &tick1)
	if tick1.RemainingSec != 1 {
		t.Fatalf("expected first tick remaining_sec=1, got %d", tick1.RemainingSec)
	}

	tick2Env := stu.waitForType(t, ws.MsgTimerTick, 2*time.Second)
	var tick2 ws.TimerTickPayload
	_ = json.Unmarshal(tick2Env.Payload, &tick2)
	if tick2.RemainingSec != 0 {
		t.Fatalf("expected second tick remaining_sec=0, got %d", tick2.RemainingSec)
	}

	// Auto-transitioned to QUESTION_CLOSED without answer-key fields.
	closedEnv := stu.waitForType(t, ws.MsgQuestionClosed, 2*time.Second)
	var closed ws.QuestionClosedPayload
	_ = json.Unmarshal(closedEnv.Payload, &closed)
	if closed.QuestionID != quiz.Questions[0].ID {
		t.Fatalf("expected closure for question 0, got %s", closed.QuestionID)
	}
	if strings.Contains(string(closedEnv.Payload), "correct_option_id") || strings.Contains(string(closedEnv.Payload), "correct_index") || strings.Contains(string(closedEnv.Payload), "question_scores") {
		t.Fatalf("timer expiry leaked answer feedback: %s", closedEnv.Payload)
	}

	if summary := room.StatusSummary(); summary.Status != ws.StatusQuestionReveal {
		t.Fatalf("expected room status QUESTION_CLOSED after ticker expiry, got %s", summary.Status)
	}
}

func TestStudentLeavePreservesAnswerAndRoom(t *testing.T) {
	instructorID := uuid.NewString()
	quiz := makeSampleQuiz(instructorID, 15)
	srv, _, room, _, _, hostToken := setupWSTestServer(t, quiz)

	host := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=host&token=%s", room.PIN(), hostToken)))
	defer host.close()
	host.waitForType(t, ws.MsgRoomState, 2*time.Second)

	leaver := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Leaver&client_id=leaver-1", room.PIN())))
	leaver.waitForType(t, ws.MsgRoomState, 2*time.Second)
	remaining := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Remaining&client_id=remaining-1", room.PIN())))
	remaining.waitForType(t, ws.MsgRoomState, 2*time.Second)
	defer remaining.close()

	host.waitUntil(t, 3*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgParticipantUpdate {
			return false
		}
		var update ws.ParticipantUpdatePayload
		_ = json.Unmarshal(env.Payload, &update)
		return update.ParticipantCount == 2
	})

	host.send(t, ws.MsgStartQuestion, nil)
	leaver.waitForType(t, ws.MsgQuestionStarted, 2*time.Second)
	remaining.waitForType(t, ws.MsgQuestionStarted, 2*time.Second)
	leaver.send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	leaver.waitForType(t, ws.MsgAnswerAck, 2*time.Second)

	leaver.send(t, ws.MsgLeaveSession, nil)
	leaver.close()

	host.waitUntil(t, 3*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgParticipantUpdate {
			return false
		}
		var update ws.ParticipantUpdatePayload
		if err := json.Unmarshal(env.Payload, &update); err != nil || update.ParticipantCount != 1 {
			return false
		}
		for _, participant := range update.Participants {
			if participant.ClientID == "leaver-1" && !participant.Connected {
				return true
			}
		}
		return false
	})

	if got := room.StatusSummary().Status; got != ws.StatusQuestionActive {
		t.Fatalf("expected room to remain active after leave, got %s", got)
	}

	remaining.send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	remaining.waitForType(t, ws.MsgAnswerAck, 2*time.Second)
	host.send(t, ws.MsgEndSession, nil)
	endEnv := host.waitForType(t, ws.MsgSessionEnd, 2*time.Second)
	var end ws.SessionEndPayload
	if err := json.Unmarshal(endEnv.Payload, &end); err != nil {
		t.Fatalf("unmarshal session end: %v", err)
	}
	if len(end.Leaderboard) != 2 {
		t.Fatalf("expected both participants to remain on leaderboard, got %d entries", len(end.Leaderboard))
	}
	leaverFound := false
	for _, entry := range end.Leaderboard {
		if entry.ClientID == "leaver-1" {
			leaverFound = true
			if entry.Score < 500 {
				t.Fatalf("expected leaving student score to remain saved, got %d", entry.Score)
			}
		}
	}
	if !leaverFound {
		t.Fatal("expected leaving student to remain on leaderboard")
	}
}

func TestAbruptDisconnectAndReconnect(t *testing.T) {
	instructorID := uuid.NewString()
	quiz := makeSampleQuiz(instructorID, 15)
	srv, _, room, _, _, hostToken := setupWSTestServer(t, quiz)

	host := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=host&token=%s", room.PIN(), hostToken)))
	defer host.close()
	host.waitForType(t, ws.MsgRoomState, 2*time.Second)

	const total = 10
	students := make([]*testWSClient, total)
	for i := 0; i < total; i++ {
		c := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Stu-%d&client_id=cid-%d", room.PIN(), i, i)))
		c.waitForType(t, ws.MsgRoomState, 2*time.Second)
		students[i] = c
	}

	host.waitUntil(t, 3*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgParticipantUpdate {
			return false
		}
		var pu ws.ParticipantUpdatePayload
		_ = json.Unmarshal(env.Payload, &pu)
		return pu.ParticipantCount == total
	})

	// Start Question 1 and let student 0 answer correctly
	host.send(t, ws.MsgStartQuestion, nil)
	students[0].waitForType(t, ws.MsgQuestionStarted, 2*time.Second)
	students[0].send(t, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	students[0].waitForType(t, ws.MsgAnswerAck, 2*time.Second)

	// Abruptly disconnect students 0..3
	for i := 0; i < 4; i++ {
		students[i].close()
	}
	defer func() {
		for i := 4; i < total; i++ {
			students[i].close()
		}
	}()

	host.waitUntil(t, 3*time.Second, func(env ws.Envelope) bool {
		if env.Type != ws.MsgParticipantUpdate {
			return false
		}
		var pu ws.ParticipantUpdatePayload
		_ = json.Unmarshal(env.Payload, &pu)
		return pu.ParticipantCount == 6
	})

	// Student 0 reconnects with same client_id and should restore score & has_answered
	reconnected := dialWS(t, wsURL(srv, fmt.Sprintf("/ws/sessions/%s?role=student&nickname=Stu-0&client_id=cid-0", room.PIN())))
	defer reconnected.close()
	stateEnv := reconnected.waitForType(t, ws.MsgRoomState, 2*time.Second)
	var state ws.RoomStatePayload
	_ = json.Unmarshal(stateEnv.Payload, &state)

	if !state.HasAnswered || state.MyScore != 0 || state.MyLastPoints != 0 {
		t.Fatalf("expected reconnect state to retain the answer without exposing scores mid-quiz, got %+v", state)
	}

	host.send(t, ws.MsgEndSession, nil)
	endEnv := reconnected.waitForType(t, ws.MsgSessionEnd, 2*time.Second)
	var end ws.SessionEndPayload
	if err := json.Unmarshal(endEnv.Payload, &end); err != nil {
		t.Fatalf("unmarshal final podium: %v", err)
	}
	for _, entry := range end.Leaderboard {
		if entry.ClientID == "cid-0" {
			if entry.Score < 500 {
				t.Fatalf("expected saved score on final podium, got %d", entry.Score)
			}
			return
		}
	}
	t.Fatal("expected reconnected participant on final podium")
}

func TestWSHandshakeValidation(t *testing.T) {
	instructorID := uuid.NewString()
	quiz := makeSampleQuiz(instructorID, 15)
	srv, _, room, tokenSvc, _, _ := setupWSTestServer(t, quiz)

	otherToken, _ := tokenSvc.GenerateToken(&models.User{
		ID:    uuid.NewString(),
		Name:  "Intruder",
		Email: "intruder@sust.edu",
	})

	cases := []struct {
		name           string
		path           string
		expectedStatus int
	}{
		{"unknown pin", "/ws/sessions/999999?role=student&nickname=Test", http.StatusNotFound},
		{"host missing token", fmt.Sprintf("/ws/sessions/%s?role=host", room.PIN()), http.StatusUnauthorized},
		{"host wrong owner", fmt.Sprintf("/ws/sessions/%s?role=host&token=%s", room.PIN(), otherToken), http.StatusForbidden},
		{"student missing nickname", fmt.Sprintf("/ws/sessions/%s?role=student", room.PIN()), http.StatusBadRequest},
		{"invalid role", fmt.Sprintf("/ws/sessions/%s?role=admin", room.PIN()), http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Get(srv.URL + tc.path)
			if err != nil {
				t.Fatalf("http get failed: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.expectedStatus {
				t.Fatalf("expected status %d, got %d", tc.expectedStatus, resp.StatusCode)
			}
		})
	}
}
