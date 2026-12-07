package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

// SessionHandler handles REST operations for live quiz sessions.
type SessionHandler struct {
	quizRepo      *db.QuizRepo
	sessionRepo   *db.SessionRepo
	hub           *ws.Hub
	publicBaseURL string
}

// NewSessionHandler creates a new SessionHandler.
func NewSessionHandler(quizRepo *db.QuizRepo, sessionRepo *db.SessionRepo, hub *ws.Hub, publicBaseURL string) *SessionHandler {
	return &SessionHandler{
		quizRepo:      quizRepo,
		sessionRepo:   sessionRepo,
		hub:           hub,
		publicBaseURL: strings.TrimRight(strings.TrimSpace(publicBaseURL), "/"),
	}
}

// CreateSession launches a live Room in the WebSocket Hub and persists a session record in SQLite.
func (h *SessionHandler) CreateSession(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.CreateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid json request body")
		return
	}

	req.QuizID = strings.TrimSpace(req.QuizID)
	if req.QuizID == "" {
		Error(w, http.StatusBadRequest, "quiz_id is required")
		return
	}

	quiz, err := h.quizRepo.GetQuizByID(r.Context(), req.QuizID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			Error(w, http.StatusNotFound, "quiz not found")
			return
		}
		Error(w, http.StatusInternalServerError, "failed to load quiz")
		return
	}

	if quiz.InstructorID != claims.UserID {
		Error(w, http.StatusForbidden, "forbidden: you do not own this quiz")
		return
	}

	sessionID := uuid.NewString()
	room, err := h.hub.CreateRoom(sessionID, quiz, claims.UserID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to initialize live session room")
		return
	}

	session := models.Session{
		ID:           sessionID,
		QuizID:       quiz.ID,
		InstructorID: claims.UserID,
		PIN:          room.PIN(),
		Status:       ws.StatusLobby,
		StartedAt:    time.Now().UTC(),
	}

	if err := h.sessionRepo.CreateSession(r.Context(), &session); err != nil {
		h.hub.RemoveRoom(room.PIN())
		Error(w, http.StatusInternalServerError, "failed to persist session")
		return
	}

	baseURL := h.publicBaseURL
	if baseURL == "" {
		baseURL = "http://" + r.Host
	}
	joinURL := baseURL + "/join?pin=" + room.PIN()

	JSON(w, http.StatusCreated, models.CreateSessionResponse{
		SessionID: session.ID,
		QuizID:    session.QuizID,
		PIN:       room.PIN(),
		Status:    session.Status,
		JoinURL:   joinURL,
	})
}

// GetSessionStatus returns lightweight status for an active room PIN so students can validate before joining.
func (h *SessionHandler) GetSessionStatus(w http.ResponseWriter, r *http.Request) {
	pin := strings.TrimSpace(r.PathValue("pin"))
	if pin == "" {
		Error(w, http.StatusBadRequest, "pin is required")
		return
	}

	room, ok := h.hub.GetRoom(pin)
	if !ok {
		Error(w, http.StatusNotFound, "session not found")
		return
	}

	JSON(w, http.StatusOK, room.StatusSummary())
}

// ListSessions returns all past and active sessions belonging to the authenticated instructor.
func (h *SessionHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	items, err := h.sessionRepo.ListSessionsByInstructor(r.Context(), claims.UserID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to retrieve sessions")
		return
	}

	for i := range items {
		if room, exists := h.hub.GetRoom(items[i].PIN); exists && room.SessionID() == items[i].ID {
			items[i].Status = room.StatusSummary().Status
		}
	}

	JSON(w, http.StatusOK, items)
}

// GetStudentHistory returns past and active sessions joined by the currently authenticated student.
func (h *SessionHandler) GetStudentHistory(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	items, err := h.sessionRepo.GetStudentSessionHistory(r.Context(), claims.UserID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to retrieve student session history")
		return
	}

	for i := range items {
		if room, exists := h.hub.GetRoom(items[i].PIN); exists && room.SessionID() == items[i].SessionID {
			items[i].Status = room.StatusSummary().Status
		}
	}

	JSON(w, http.StatusOK, items)
}

// SetSessionAnswersRevealed changes post-session answer visibility for the owning instructor.
func (h *SessionHandler) SetSessionAnswersRevealed(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.hub.Flush(r.Context()); err != nil {
		Error(w, http.StatusInternalServerError, "failed to flush session responses")
		return
	}
	var req struct {
		Revealed *bool `json:"revealed"`
	}
	revealed := true
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			Error(w, http.StatusBadRequest, "invalid json request body")
			return
		}
	}
	if req.Revealed != nil {
		revealed = *req.Revealed
	}
	sessionID := strings.TrimSpace(r.PathValue("id"))
	err := h.sessionRepo.SetSessionAnswersRevealed(r.Context(), sessionID, claims.UserID, revealed)
	switch {
	case errors.Is(err, db.ErrNotFound):
		Error(w, http.StatusNotFound, "session not found")
		return
	case errors.Is(err, db.ErrForbidden):
		Error(w, http.StatusForbidden, "forbidden: you do not own this session")
		return
	case errors.Is(err, db.ErrSessionActive):
		Error(w, http.StatusConflict, "session is still in progress")
		return
	case err != nil:
		Error(w, http.StatusInternalServerError, "failed to update answer visibility")
		return
	}

	h.hub.SetSessionAnswersRevealed(sessionID, revealed)
	JSON(w, http.StatusOK, map[string]any{
		"session_id":       sessionID,
		"answers_revealed": revealed,
	})
}

// GetSessionReview returns an answer key to the owner or to a participant after instructor reveal.
func (h *SessionHandler) GetSessionReview(w http.ResponseWriter, r *http.Request) {
	if err := h.hub.Flush(r.Context()); err != nil {
		Error(w, http.StatusInternalServerError, "failed to flush session responses")
		return
	}
	sessionID := strings.TrimSpace(r.PathValue("id"))
	session, err := h.sessionRepo.GetSessionByID(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			Error(w, http.StatusNotFound, "session not found")
			return
		}
		Error(w, http.StatusInternalServerError, "failed to load session")
		return
	}
	if session.Status != "COMPLETED" && session.Status != "ENDED" {
		Error(w, http.StatusConflict, "Session is still in progress")
		return
	}

	claims, authenticated := auth.UserFromContext(r.Context())
	instructor := authenticated && claims.Role == models.RoleInstructor
	var userID, participantID string
	if instructor {
		if claims.UserID != session.InstructorID {
			Error(w, http.StatusForbidden, "forbidden: you do not own this session")
			return
		}
	} else if authenticated {
		if claims.Role != models.RoleStudent {
			Error(w, http.StatusForbidden, "forbidden: student role required")
			return
		}
		userID = claims.UserID
	} else {
		participantID = strings.TrimSpace(r.URL.Query().Get("participant_id"))
		if participantID == "" {
			if nickname := strings.TrimSpace(r.URL.Query().Get("nickname")); nickname != "" {
				participantID = "nickname:" + nickname
			}
		}
		if participantID == "" {
			Error(w, http.StatusBadRequest, "participant_id or nickname is required")
			return
		}
	}

	review, err := h.sessionRepo.GetSessionReview(r.Context(), sessionID, userID, participantID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			Error(w, http.StatusNotFound, "session not found")
			return
		}
		Error(w, http.StatusInternalServerError, "failed to load session review")
		return
	}
	if !instructor && !review.ParticipantMatched {
		Error(w, http.StatusForbidden, "participant not found in this session")
		return
	}
	if !instructor && !review.AnswersRevealed {
		Error(w, http.StatusForbidden, "Answers have not been revealed by the instructor yet.")
		return
	}
	JSON(w, http.StatusOK, review)
}
