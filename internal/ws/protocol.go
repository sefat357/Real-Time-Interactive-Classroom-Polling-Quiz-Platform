package ws

import (
	"encoding/json"
	"time"
)

// Client/Server WebSocket role constants.
const (
	RoleHost    = "host"
	RoleStudent = "student"
)

// Room lifecycle state constants.
const (
	StatusLobby          = "LOBBY"
	StatusQuestionActive = "QUESTION_ACTIVE"
	StatusQuestionClosed = "QUESTION_CLOSED"
	StatusQuestionReveal = StatusQuestionClosed
	StatusCompleted      = "COMPLETED"
)

// WebSocket message type constants.
const (
	// Host -> Server
	MsgStartQuestion  = "START_QUESTION"
	MsgRevealQuestion = "REVEAL_QUESTION"
	MsgCloseQuestion  = "CLOSE_QUESTION"
	MsgNextQuestion   = "NEXT_QUESTION"
	MsgEndSession     = "END_SESSION"
	MsgQAMarkAnswered = "QA_MARK_ANSWERED"

	// Student / Any -> Server
	MsgSubmitAnswer = "SUBMIT_ANSWER"
	MsgLeaveSession = "LEAVE_SESSION"
	MsgQASubmit     = "QA_SUBMIT"
	MsgQAUpvote     = "QA_UPVOTE"

	// Server -> Client / All
	MsgRoomState         = "ROOM_STATE"
	MsgParticipantUpdate = "PARTICIPANT_UPDATE"
	MsgQuestionStarted   = "QUESTION_STARTED"
	MsgTimerTick         = "TIMER_TICK"
	MsgAnswerAck         = "ANSWER_ACK"
	MsgTallyUpdate       = "TALLY_UPDATE"
	MsgQuestionResult    = "QUESTION_RESULT"
	MsgQAUpdate          = "QA_UPDATE"
	MsgSessionEnd        = "SESSION_END"
	MsgQuestionClosed    = "QUESTION_CLOSED"
	MsgAnswersRevealed   = "ANSWERS_REVEALED"
	MsgError             = "ERROR"
)

// Envelope is the unified JSON message wrapper for all WebSocket frames.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// StartQuestionPayload is sent by the host to start a question.
type StartQuestionPayload struct {
	QuestionIndex *int `json:"question_index,omitempty"`
}

// QAMarkAnsweredPayload is sent by the host to mark a Q&A item as answered.
type QAMarkAnsweredPayload struct {
	QAID       string `json:"qa_id"`
	IsAnswered *bool  `json:"is_answered,omitempty"`
}

// SubmitAnswerPayload is sent by a student to answer the active question.
type SubmitAnswerPayload struct {
	QuestionID string `json:"question_id"`
	OptionID   string `json:"option_id"`
}

// QASubmitPayload is sent by a participant to post a new Q&A question.
type QASubmitPayload struct {
	Content string `json:"content"`
}

// QAUpvotePayload is sent by a participant to toggle an upvote on a Q&A item.
type QAUpvotePayload struct {
	QAID string `json:"qa_id"`
}

// PublicOption is the option view sent to clients without exposing is_correct.
type PublicOption struct {
	ID         string `json:"id"`
	OptionText string `json:"option_text"`
	OrderIndex int    `json:"order_index"`
}

// PublicQuestion is the question view sent to clients without exposing answer keys.
type PublicQuestion struct {
	ID           string         `json:"id"`
	QuestionText string         `json:"question_text"`
	QuestionType string         `json:"question_type"`
	TimeLimitSec int            `json:"time_limit_sec"`
	Points       int            `json:"points"`
	OrderIndex   int            `json:"order_index"`
	Options      []PublicOption `json:"options"`
}

// ParticipantInfo describes a student participant in the room.
type ParticipantInfo struct {
	ClientID  string `json:"client_id"`
	Nickname  string `json:"nickname"`
	Score     int    `json:"score"`
	Connected bool   `json:"connected"`
}

// LeaderboardEntry represents a ranked participant on the leaderboard.
type LeaderboardEntry struct {
	Rank          int    `json:"rank"`
	ClientID      string `json:"client_id"`
	Nickname      string `json:"nickname"`
	Score         int    `json:"score"`
	CorrectCount  int    `json:"correct_count"`
	TotalAnswered int    `json:"total_answered"`
}

// QAItem represents an in-memory Q&A question with upvote tracking.
type QAItem struct {
	ID              string    `json:"id"`
	SessionID       string    `json:"session_id"`
	StudentID       string    `json:"student_id"`
	StudentNickname string    `json:"student_nickname"`
	Content         string    `json:"content"`
	Upvotes         int       `json:"upvotes"`
	UpvoterIDs      []string  `json:"upvoter_ids"`
	IsAnswered      bool      `json:"is_answered"`
	CreatedAt       time.Time `json:"created_at"`
}

// RoomStatePayload is sent immediately upon connection or reconnection.
type RoomStatePayload struct {
	SessionID            string             `json:"session_id"`
	QuizID               string             `json:"quiz_id"`
	QuizTitle            string             `json:"quiz_title"`
	PIN                  string             `json:"pin"`
	Status               string             `json:"status"`
	Role                 string             `json:"role"`
	ClientID             string             `json:"client_id"`
	CurrentQuestionIndex int                `json:"current_question_index"`
	TotalQuestions       int                `json:"total_questions"`
	ParticipantCount     int                `json:"participant_count"`
	RemainingSec         int                `json:"remaining_sec"`
	CurrentQuestion      *PublicQuestion    `json:"current_question,omitempty"`
	Tallies              map[string]int     `json:"tallies,omitempty"`
	CorrectOptionID      string             `json:"correct_option_id,omitempty"`
	AnswersRevealed      bool               `json:"answers_revealed"`
	HasAnswered          bool               `json:"has_answered"`
	SelectedOptionID     string             `json:"selected_option_id,omitempty"`
	MyScore              int                `json:"my_score"`
	MyLastPoints         int                `json:"my_last_points,omitempty"`
	Participants         []ParticipantInfo  `json:"participants,omitempty"`
	Leaderboard          []LeaderboardEntry `json:"leaderboard,omitempty"`
	QAItems              []QAItem           `json:"qa_items"`
}

// ParticipantUpdatePayload broadcasts updated participant counts and list.
type ParticipantUpdatePayload struct {
	ParticipantCount int               `json:"participant_count"`
	Participants     []ParticipantInfo `json:"participants"`
}

// QuestionStartedPayload broadcasts the active question with answer keys stripped.
type QuestionStartedPayload struct {
	QuestionIndex  int            `json:"question_index"`
	TotalQuestions int            `json:"total_questions"`
	RemainingSec   int            `json:"remaining_sec"`
	Question       PublicQuestion `json:"question"`
}

// TimerTickPayload broadcasts server-authoritative remaining seconds.
type TimerTickPayload struct {
	QuestionID   string `json:"question_id"`
	RemainingSec int    `json:"remaining_sec"`
	TotalSec     int    `json:"total_sec"`
}

// AnswerAckPayload confirms acceptance of a student's submission.
type AnswerAckPayload struct {
	QuestionID     string `json:"question_id"`
	OptionID       string `json:"option_id"`
	Accepted       bool   `json:"accepted"`
	ResponseTimeMS int    `json:"response_time_ms"`
}

// TallyUpdatePayload broadcasts live option distribution counts.
type TallyUpdatePayload struct {
	QuestionID       string         `json:"question_id"`
	Tallies          map[string]int `json:"tallies"`
	TotalResponses   int            `json:"total_responses"`
	ParticipantCount int            `json:"participant_count"`
}

// QuestionResultPayload reveals the correct option, final tallies, and leaderboard.
type QuestionResultPayload struct {
	QuestionID      string             `json:"question_id"`
	QuestionIndex   int                `json:"question_index"`
	CorrectOptionID string             `json:"correct_option_id,omitempty"`
	Tallies         map[string]int     `json:"tallies"`
	TotalResponses  int                `json:"total_responses"`
	QuestionScores  map[string]int     `json:"question_scores,omitempty"`
	Leaderboard     []LeaderboardEntry `json:"leaderboard"`
}

type QuestionClosedPayload struct {
	QuestionID     string         `json:"question_id"`
	QuestionIndex  int            `json:"question_index"`
	TotalResponses int            `json:"total_responses"`
	Tallies        map[string]int `json:"tallies"`
}

type AnswersRevealedPayload struct {
	SessionID       string `json:"session_id"`
	AnswersRevealed bool   `json:"answers_revealed"`
}

// QAUpdatePayload broadcasts the sorted Q&A list.
type QAUpdatePayload struct {
	Items []QAItem `json:"items"`
}

// SessionEndPayload broadcasts the final leaderboard and Q&A summary.
type SessionEndPayload struct {
	SessionID       string             `json:"session_id"`
	PIN             string             `json:"pin"`
	AnswersRevealed bool               `json:"answers_revealed"`
	Leaderboard     []LeaderboardEntry `json:"leaderboard"`
	QAItems         []QAItem           `json:"qa_items"`
}

// ErrorPayload conveys a protocol or validation error to a client.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RoomStatusSummary is a lightweight snapshot for REST join validation.
type RoomStatusSummary struct {
	SessionID        string `json:"session_id"`
	QuizTitle        string `json:"quiz_title"`
	PIN              string `json:"pin"`
	Status           string `json:"status"`
	ParticipantCount int    `json:"participant_count"`
}

func marshalEnvelope(msgType string, payload any) ([]byte, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	return json.Marshal(Envelope{
		Type:    msgType,
		Payload: raw,
	})
}
