package ws_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

func newTestQuiz() *models.Quiz {
	return &models.Quiz{
		ID:           "quiz-reconnect-1",
		InstructorID: "inst-1",
		Title:        "Reconnect Hardening Quiz",
		Questions: []models.Question{
			{
				ID:           "q-1",
				QuizID:       "quiz-reconnect-1",
				QuestionText: "Which HTTP status indicates a successful WebSocket upgrade?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 30,
				Points:       1000,
				OrderIndex:   0,
				Options: []models.Option{
					{ID: "opt-1a", QuestionID: "q-1", OptionText: "101 Switching Protocols", IsCorrect: true, OrderIndex: 0},
					{ID: "opt-1b", QuestionID: "q-1", OptionText: "200 OK", IsCorrect: false, OrderIndex: 1},
				},
			},
			{
				ID:           "q-2",
				QuizID:       "quiz-reconnect-1",
				QuestionText: "Which Go package owns live room state?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 25,
				Points:       1000,
				OrderIndex:   1,
				Options: []models.Option{
					{ID: "opt-2a", QuestionID: "q-2", OptionText: "internal/ws", IsCorrect: true, OrderIndex: 0},
					{ID: "opt-2b", QuestionID: "q-2", OptionText: "internal/db", IsCorrect: false, OrderIndex: 1},
				},
			},
		},
	}
}

func setupReconnectWSTestServer(t testing.TB, quiz *models.Quiz) (*httptest.Server, *ws.Hub, *ws.Room, string) {
	t.Helper()

	tokenSvc := auth.NewTokenService("ws-reconnect-test-secret-key")
	hub := ws.NewHub(ws.NoopSink{})
	handler := ws.NewHandler(hub, tokenSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/sessions/{pin}", handler.ServeWS)
	srv := httptest.NewServer(mux)

	t.Cleanup(func() {
		srv.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})

	room, err := hub.CreateRoom("sess-reconnect-1", quiz, "inst-1")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	hostToken, err := tokenSvc.GenerateToken(&models.User{
		ID:    "inst-1",
		Name:  "Prof. Test",
		Email: "prof@test.edu",
		Role:  models.RoleInstructor,
	})
	if err != nil {
		t.Fatalf("generate host token: %v", err)
	}

	return srv, hub, room, hostToken
}

func readEnvelopeOfType(t *testing.T, conn *websocket.Conn, msgType string) ws.Envelope {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read ws waiting for %s: %v", msgType, err)
		}
		var env ws.Envelope
		if err := json.Unmarshal(data, &env); err == nil && env.Type == msgType {
			return env
		}
	}
}

func writeEnvelope(t *testing.T, conn *websocket.Conn, msgType string, payload any) {
	t.Helper()
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal %s payload: %v", msgType, err)
		}
		raw = b
	}
	if err := conn.WriteJSON(ws.Envelope{Type: msgType, Payload: raw}); err != nil {
		t.Fatalf("write %s: %v", msgType, err)
	}
}

func TestStudentMidQuestionReconnectAndDoubleSubmitPrevention(t *testing.T) {
	quiz := newTestQuiz()
	srv, _, room, hostToken := setupReconnectWSTestServer(t, quiz)
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	hostConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+room.PIN()+"?role=host&token="+hostToken, nil)
	if err != nil {
		t.Fatalf("dial host: %v", err)
	}
	defer hostConn.Close()
	readEnvelopeOfType(t, hostConn, ws.MsgRoomState)

	const reconnectToken = "tok-student-ayesha"
	stuURL := wsBase + "/ws/sessions/" + room.PIN() + "?role=student&nickname=Ayesha&reconnect_token=" + reconnectToken
	stuConn, _, err := websocket.DefaultDialer.Dial(stuURL, nil)
	if err != nil {
		t.Fatalf("dial student: %v", err)
	}
	initialStateEnv := readEnvelopeOfType(t, stuConn, ws.MsgRoomState)
	var initialState ws.RoomStatePayload
	if err := json.Unmarshal(initialStateEnv.Payload, &initialState); err != nil {
		t.Fatalf("unmarshal initial ROOM_STATE: %v", err)
	}
	if initialState.Status != ws.StatusLobby || initialState.ClientID != reconnectToken {
		t.Fatalf("unexpected initial ROOM_STATE: %+v", initialState)
	}

	// Host starts question 1.
	writeEnvelope(t, hostConn, ws.MsgStartQuestion, nil)
	readEnvelopeOfType(t, hostConn, ws.MsgQuestionStarted)
	readEnvelopeOfType(t, stuConn, ws.MsgQuestionStarted)

	// Student submits answer once.
	writeEnvelope(t, stuConn, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	ackEnv := readEnvelopeOfType(t, stuConn, ws.MsgAnswerAck)
	var ack ws.AnswerAckPayload
	if err := json.Unmarshal(ackEnv.Payload, &ack); err != nil || !ack.Accepted {
		t.Fatalf("expected accepted ANSWER_ACK, got %s err=%v", string(ackEnv.Payload), err)
	}

	// Simulate abrupt drop / browser refresh mid-question.
	_ = stuConn.Close()

	reconn, _, err := websocket.DefaultDialer.Dial(stuURL, nil)
	if err != nil {
		t.Fatalf("reconnect student: %v", err)
	}
	defer reconn.Close()

	reconnEnv := readEnvelopeOfType(t, reconn, ws.MsgRoomState)
	var reconnState ws.RoomStatePayload
	if err := json.Unmarshal(reconnEnv.Payload, &reconnState); err != nil {
		t.Fatalf("unmarshal reconnect ROOM_STATE: %v", err)
	}

	if reconnState.Status != ws.StatusQuestionActive {
		t.Fatalf("expected QUESTION_ACTIVE on reconnect, got %s", reconnState.Status)
	}
	if reconnState.CurrentQuestion == nil || reconnState.CurrentQuestion.ID != quiz.Questions[0].ID {
		t.Fatalf("expected active question %s on reconnect, got %+v", quiz.Questions[0].ID, reconnState.CurrentQuestion)
	}
	if reconnState.RemainingSec <= 0 {
		t.Fatalf("expected positive remaining_sec on reconnect, got %d", reconnState.RemainingSec)
	}
	if !reconnState.HasAnswered || reconnState.SelectedOptionID != quiz.Questions[0].Options[0].ID {
		t.Fatalf("expected answered state restored (has_answered=true, selected=%s), got %+v", quiz.Questions[0].Options[0].ID, reconnState)
	}
	if reconnState.CorrectOptionID != "" {
		t.Fatalf("anti-cheat violation: correct_option_id leaked during QUESTION_ACTIVE reconnect: %q", reconnState.CorrectOptionID)
	}
	if reconnState.MyScore != 0 {
		t.Fatalf("anti-cheat parity: score should remain hidden until session completes, got %d", reconnState.MyScore)
	}

	// Double-submit attempt after reconnect must be rejected server-side.
	writeEnvelope(t, reconn, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	errEnv := readEnvelopeOfType(t, reconn, ws.MsgError)
	var errPayload ws.ErrorPayload
	if err := json.Unmarshal(errEnv.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal ERROR: %v", err)
	}
	if errPayload.Code != "ALREADY_ANSWERED" {
		t.Fatalf("expected ALREADY_ANSWERED error code, got %+v", errPayload)
	}
	if reconnState.Tallies[quiz.Questions[0].Options[0].ID] != 1 {
		t.Fatalf("expected tally to remain 1, got %v", reconnState.Tallies)
	}

	// Host closes question, student reconnects in QUESTION_CLOSED state -> still no answer key leak.
	writeEnvelope(t, hostConn, ws.MsgCloseQuestion, nil)
	readEnvelopeOfType(t, reconn, ws.MsgQuestionClosed)
	_ = reconn.Close()

	closedReconn, _, err := websocket.DefaultDialer.Dial(stuURL, nil)
	if err != nil {
		t.Fatalf("reconnect in QUESTION_CLOSED: %v", err)
	}
	defer closedReconn.Close()

	closedEnv := readEnvelopeOfType(t, closedReconn, ws.MsgRoomState)
	var closedState ws.RoomStatePayload
	if err := json.Unmarshal(closedEnv.Payload, &closedState); err != nil {
		t.Fatalf("unmarshal closed ROOM_STATE: %v", err)
	}
	if closedState.Status != ws.StatusQuestionClosed || closedState.CorrectOptionID != "" || !closedState.HasAnswered {
		t.Fatalf("unexpected QUESTION_CLOSED reconnect state: %+v", closedState)
	}
	if closedState.Tallies[quiz.Questions[0].Options[0].ID] != 1 {
		t.Fatalf("expected tally 1 after duplicate attempt, got %v", closedState.Tallies)
	}
}

func TestStudentReconnectCompletedRespectsAnswersRevealed(t *testing.T) {
	quiz := newTestQuiz()
	srv, _, room, hostToken := setupReconnectWSTestServer(t, quiz)
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	hostConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+room.PIN()+"?role=host&token="+hostToken, nil)
	if err != nil {
		t.Fatalf("dial host: %v", err)
	}
	defer hostConn.Close()
	readEnvelopeOfType(t, hostConn, ws.MsgRoomState)

	stuURL := wsBase + "/ws/sessions/" + room.PIN() + "?role=student&nickname=Rafiq&reconnect_token=tok-rafiq"
	stuConn, _, err := websocket.DefaultDialer.Dial(stuURL, nil)
	if err != nil {
		t.Fatalf("dial student: %v", err)
	}
	readEnvelopeOfType(t, stuConn, ws.MsgRoomState)

	writeEnvelope(t, hostConn, ws.MsgStartQuestion, nil)
	readEnvelopeOfType(t, stuConn, ws.MsgQuestionStarted)

	writeEnvelope(t, stuConn, ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	readEnvelopeOfType(t, stuConn, ws.MsgAnswerAck)

	writeEnvelope(t, hostConn, ws.MsgEndSession, nil)
	readEnvelopeOfType(t, stuConn, ws.MsgSessionEnd)
	_ = stuConn.Close()

	// Reconnect while answers_revealed is false.
	reconnHidden, _, err := websocket.DefaultDialer.Dial(stuURL, nil)
	if err != nil {
		t.Fatalf("reconnect completed (hidden): %v", err)
	}
	hiddenEnv := readEnvelopeOfType(t, reconnHidden, ws.MsgRoomState)
	_ = reconnHidden.Close()

	var hiddenState ws.RoomStatePayload
	if err := json.Unmarshal(hiddenEnv.Payload, &hiddenState); err != nil {
		t.Fatalf("unmarshal completed ROOM_STATE (hidden): %v", err)
	}
	if hiddenState.Status != ws.StatusCompleted || hiddenState.AnswersRevealed || hiddenState.CorrectOptionID != "" {
		t.Fatalf("expected COMPLETED with hidden answers, got %+v", hiddenState)
	}
	if hiddenState.MyScore <= 0 || len(hiddenState.Leaderboard) != 1 {
		t.Fatalf("expected preserved score and leaderboard on completed reconnect, got score=%d lb=%+v", hiddenState.MyScore, hiddenState.Leaderboard)
	}

	// Instructor reveals answers, then student reconnects again.
	if !room.SetAnswersRevealed(true) {
		t.Fatalf("expected SetAnswersRevealed(true) to succeed")
	}

	reconnShown, _, err := websocket.DefaultDialer.Dial(stuURL, nil)
	if err != nil {
		t.Fatalf("reconnect completed (revealed): %v", err)
	}
	defer reconnShown.Close()

	shownEnv := readEnvelopeOfType(t, reconnShown, ws.MsgRoomState)
	var shownState ws.RoomStatePayload
	if err := json.Unmarshal(shownEnv.Payload, &shownState); err != nil {
		t.Fatalf("unmarshal completed ROOM_STATE (revealed): %v", err)
	}
	if !shownState.AnswersRevealed || shownState.CorrectOptionID != quiz.Questions[0].Options[0].ID {
		t.Fatalf("expected answers_revealed=true and correct_option_id=%s, got %+v", quiz.Questions[0].Options[0].ID, shownState)
	}
	if shownState.MyScore != hiddenState.MyScore {
		t.Fatalf("expected preserved score %d across reconnects, got %d", hiddenState.MyScore, shownState.MyScore)
	}
}

func TestDuplicateNicknameRejectionAndSameTokenReclaim(t *testing.T) {
	quiz := newTestQuiz()
	srv, _, room, hostToken := setupReconnectWSTestServer(t, quiz)
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	hostConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+room.PIN()+"?role=host&token="+hostToken, nil)
	if err != nil {
		t.Fatalf("dial host: %v", err)
	}
	defer hostConn.Close()
	readEnvelopeOfType(t, hostConn, ws.MsgRoomState)

	// Student 1 connects as "Alice" with token 1.
	stu1URL := wsBase + "/ws/sessions/" + room.PIN() + "?role=student&nickname=Alice&reconnect_token=tok-alice-1"
	stu1Conn, _, err := websocket.DefaultDialer.Dial(stu1URL, nil)
	if err != nil {
		t.Fatalf("dial student 1: %v", err)
	}
	readEnvelopeOfType(t, stu1Conn, ws.MsgRoomState)

	// Student 2 attempts to join with active nickname "alice" (case-insensitive) and a different token.
	stu2URL := wsBase + "/ws/sessions/" + room.PIN() + "?role=student&nickname=alice&reconnect_token=tok-impostor-2"
	stu2Conn, _, err := websocket.DefaultDialer.Dial(stu2URL, nil)
	if err != nil {
		t.Fatalf("dial student 2: %v", err)
	}
	defer stu2Conn.Close()

	errEnv := readEnvelopeOfType(t, stu2Conn, ws.MsgError)
	var errPayload ws.ErrorPayload
	if err := json.Unmarshal(errEnv.Payload, &errPayload); err != nil {
		t.Fatalf("unmarshal duplicate nickname error: %v", err)
	}
	if errPayload.Code != "DUPLICATE_NICKNAME" {
		t.Fatalf("expected DUPLICATE_NICKNAME, got %+v", errPayload)
	}

	// Verify rejected connection is closed cleanly and did not inflate participant count.
	_ = stu2Conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, readErr := stu2Conn.ReadMessage(); readErr == nil {
		t.Fatalf("expected rejected duplicate client connection to close")
	}
	if summary := room.StatusSummary(); summary.ParticipantCount != 1 {
		t.Fatalf("expected participant count to stay 1, got %d", summary.ParticipantCount)
	}

	// Student 1 disconnects and reclaims "Alice" seamlessly using matching reconnect token.
	_ = stu1Conn.Close()

	// Brief wait to ensure unregister runs before reclaim, and also test immediate reclaim.
	time.Sleep(30 * time.Millisecond)

	reclaimConn, _, err := websocket.DefaultDialer.Dial(stu1URL, nil)
	if err != nil {
		t.Fatalf("reclaim Alice with matching token: %v", err)
	}
	defer reclaimConn.Close()

	reclaimEnv := readEnvelopeOfType(t, reclaimConn, ws.MsgRoomState)
	var reclaimState ws.RoomStatePayload
	if err := json.Unmarshal(reclaimEnv.Payload, &reclaimState); err != nil {
		t.Fatalf("unmarshal reclaim ROOM_STATE: %v", err)
	}
	if reclaimState.ClientID != "tok-alice-1" {
		t.Fatalf("expected reclaimed client_id tok-alice-1, got %s", reclaimState.ClientID)
	}
	if summary := room.StatusSummary(); summary.ParticipantCount != 1 {
		t.Fatalf("expected participant count 1 after reclaim, got %d", summary.ParticipantCount)
	}
}
