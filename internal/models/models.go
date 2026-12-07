package models

import "time"

const (
	// RoleInstructor identifies an instructor account capable of managing quizzes and hosting sessions.
	RoleInstructor = "instructor"
	// RoleStudent identifies a student account capable of joining sessions and viewing personal history.
	RoleStudent = "student"
)

// User represents a registered platform account (instructor or student).
type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// UserResponse is the safe public representation of a User.
type UserResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// RegisterRequest contains registration payload.
type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// LoginRequest contains login credentials.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthResponse returns the JWT token and user profile.
type AuthResponse struct {
	Token string       `json:"token"`
	User  UserResponse `json:"user"`
}

// Option represents a choice for a quiz question.
type Option struct {
	ID         string `json:"id"`
	QuestionID string `json:"question_id"`
	OptionText string `json:"option_text"`
	IsCorrect  bool   `json:"is_correct"`
	OrderIndex int    `json:"order_index"`
}

// Question represents a quiz question with its choices.
type Question struct {
	ID           string   `json:"id"`
	QuizID       string   `json:"quiz_id"`
	QuestionText string   `json:"question_text"`
	QuestionType string   `json:"question_type"`
	TimeLimitSec int      `json:"time_limit_sec"`
	Points       int      `json:"points"`
	OrderIndex   int      `json:"order_index"`
	Options      []Option `json:"options"`
}

// Quiz represents a quiz and its questions.
type Quiz struct {
	ID            string     `json:"id"`
	InstructorID  string     `json:"instructor_id"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	QuestionCount int        `json:"question_count,omitempty"`
	SessionCount  int        `json:"session_count"`
	CanEdit       bool       `json:"can_edit"`
	CreatedAt     time.Time  `json:"created_at"`
	Questions     []Question `json:"questions,omitempty"`
}

// CreateOptionRequest represents an option in a quiz creation payload.
type CreateOptionRequest struct {
	OptionText string `json:"option_text"`
	IsCorrect  bool   `json:"is_correct"`
}

// CreateQuestionRequest represents a question in a quiz creation payload.
type CreateQuestionRequest struct {
	QuestionText string                `json:"question_text"`
	QuestionType string                `json:"question_type,omitempty"`
	TimeLimitSec int                   `json:"time_limit_sec,omitempty"`
	Points       int                   `json:"points,omitempty"`
	Options      []CreateOptionRequest `json:"options"`
}

// CreateQuizRequest represents the full payload for creating a quiz.
type CreateQuizRequest struct {
	Title       string                  `json:"title"`
	Description string                  `json:"description,omitempty"`
	Questions   []CreateQuestionRequest `json:"questions"`
}

// Session represents a live quiz room run by an instructor.
type Session struct {
	ID              string     `json:"id"`
	QuizID          string     `json:"quiz_id"`
	InstructorID    string     `json:"instructor_id"`
	PIN             string     `json:"pin"`
	Status          string     `json:"status"`
	AnswersRevealed bool       `json:"answers_revealed"`
	StartedAt       time.Time  `json:"started_at"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
}

// CreateSessionRequest contains the quiz_id to launch a live session.
type CreateSessionRequest struct {
	QuizID string `json:"quiz_id"`
}

// CreateSessionResponse returns the newly launched live session details.
type CreateSessionResponse struct {
	SessionID string `json:"session_id"`
	QuizID    string `json:"quiz_id"`
	PIN       string `json:"pin"`
	Status    string `json:"status"`
	JoinURL   string `json:"join_url"`
}

// SessionListItem represents a historical or active session summary for the instructor dashboard.
type SessionListItem struct {
	ID              string     `json:"id"`
	QuizID          string     `json:"quiz_id"`
	QuizTitle       string     `json:"quiz_title"`
	InstructorID    string     `json:"instructor_id"`
	PIN             string     `json:"pin"`
	Status          string     `json:"status"`
	AnswersRevealed bool       `json:"answers_revealed"`
	StartedAt       time.Time  `json:"started_at"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
}

type SessionReview struct {
	SessionID          string                  `json:"session_id"`
	QuizTitle          string                  `json:"quiz_title"`
	Status             string                  `json:"status"`
	AnswersRevealed    bool                    `json:"answers_revealed"`
	Questions          []SessionReviewQuestion `json:"questions"`
	ParticipantMatched bool                    `json:"-"`
}

type SessionReviewQuestion struct {
	QuestionID     string                `json:"question_id"`
	Text           string                `json:"text"`
	QuestionType   string                `json:"question_type"`
	Options        []SessionReviewOption `json:"options"`
	CorrectIndex   int                   `json:"correct_index"`
	SelectedOption *int                  `json:"selected_option"`
	IsCorrect      bool                  `json:"is_correct"`
	PointsEarned   int                   `json:"points_earned"`
}

type SessionReviewOption struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

// Response represents a student's answer submission for a question.
type Response struct {
	ID               string    `json:"id"`
	SessionID        string    `json:"session_id"`
	QuestionID       string    `json:"question_id"`
	StudentID        string    `json:"student_id"`
	StudentNickname  string    `json:"student_nickname"`
	SelectedOptionID *string   `json:"selected_option_id,omitempty"`
	IsCorrect        bool      `json:"is_correct"`
	ResponseTimeMS   int       `json:"response_time_ms"`
	ScoreAwarded     int       `json:"score_awarded"`
	SubmittedAt      time.Time `json:"submitted_at"`
}

// QAQuestion represents a live Q&A question posted by a student during a session.
type QAQuestion struct {
	ID              string    `json:"id"`
	SessionID       string    `json:"session_id"`
	StudentID       string    `json:"student_id"`
	StudentNickname string    `json:"student_nickname"`
	Content         string    `json:"content"`
	Upvotes         int       `json:"upvotes"`
	IsAnswered      bool      `json:"is_answered"`
	CreatedAt       time.Time `json:"created_at"`
}

// Participant represents a student participant record persisted per session.
type Participant struct {
	ID        string    `json:"id"`
	SessionID string    `json:"session_id"`
	ClientID  string    `json:"client_id"`
	UserID    *string   `json:"user_id,omitempty"`
	Nickname  string    `json:"nickname"`
	Score     int       `json:"score"`
	JoinedAt  time.Time `json:"joined_at"`
}

// StudentSessionHistoryItem represents a session joined by an authenticated student.
type StudentSessionHistoryItem struct {
	SessionID       string    `json:"session_id"`
	QuizTitle       string    `json:"quiz_title"`
	PIN             string    `json:"pin"`
	JoinedAt        time.Time `json:"joined_at"`
	Score           int       `json:"score"`
	Rank            int       `json:"rank,omitempty"`
	Status          string    `json:"status"`
	AnswersRevealed bool      `json:"answers_revealed"`
}
