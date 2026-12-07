package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

// QuizHandler handles REST operations for quizzes.
type QuizHandler struct {
	quizRepo *db.QuizRepo
}

// NewQuizHandler creates a new QuizHandler.
func NewQuizHandler(quizRepo *db.QuizRepo) *QuizHandler {
	return &QuizHandler{quizRepo: quizRepo}
}

// CreateQuiz creates a new quiz with nested questions and options.
func (h *QuizHandler) CreateQuiz(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.CreateQuizRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid json request body")
		return
	}
	if err := normalizeQuizRequest(&req, true); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		Error(w, http.StatusBadRequest, "quiz title is required")
		return
	}
	if len(req.Questions) == 0 {
		Error(w, http.StatusBadRequest, "at least one question is required")
		return
	}

	questions := make([]models.Question, len(req.Questions))
	for qIdx, qReq := range req.Questions {
		qText := strings.TrimSpace(qReq.QuestionText)
		if qText == "" {
			Error(w, http.StatusBadRequest, "question text cannot be empty")
			return
		}
		if len(qReq.Options) < 2 {
			Error(w, http.StatusBadRequest, "each question must have at least 2 options")
			return
		}

		timeLimit := qReq.TimeLimitSec
		if timeLimit <= 0 {
			timeLimit = 30
		}
		points := qReq.Points
		if points <= 0 {
			points = 1000
		}
		qType := strings.TrimSpace(qReq.QuestionType)
		if qType == "" {
			qType = "MULTIPLE_CHOICE"
		}

		options := make([]models.Option, len(qReq.Options))
		for oIdx, oReq := range qReq.Options {
			optText := strings.TrimSpace(oReq.OptionText)
			if optText == "" {
				Error(w, http.StatusBadRequest, "option text cannot be empty")
				return
			}
			options[oIdx] = models.Option{
				ID:         uuid.NewString(),
				OptionText: optText,
				IsCorrect:  oReq.IsCorrect,
				OrderIndex: oIdx,
			}
		}

		questions[qIdx] = models.Question{
			ID:           uuid.NewString(),
			QuestionText: qText,
			QuestionType: qType,
			TimeLimitSec: timeLimit,
			Points:       points,
			OrderIndex:   qIdx,
			Options:      options,
		}
	}

	quiz := models.Quiz{
		ID:            uuid.NewString(),
		InstructorID:  claims.UserID,
		Title:         req.Title,
		Description:   strings.TrimSpace(req.Description),
		QuestionCount: len(questions),
		CanEdit:       true,
		CreatedAt:     time.Now().UTC(),
		Questions:     questions,
	}

	if err := h.quizRepo.CreateQuiz(r.Context(), &quiz); err != nil {
		Error(w, http.StatusInternalServerError, "failed to create quiz")
		return
	}

	JSON(w, http.StatusCreated, quiz)
}

// ListQuizzes lists all quizzes belonging to the authenticated instructor.
func (h *QuizHandler) ListQuizzes(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	quizzes, err := h.quizRepo.GetQuizzesByInstructorID(r.Context(), claims.UserID)
	if err != nil {
		Error(w, http.StatusInternalServerError, "failed to retrieve quizzes")
		return
	}

	JSON(w, http.StatusOK, quizzes)
}

// GetQuiz retrieves a single quiz with all nested questions and options.
func (h *QuizHandler) GetQuiz(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	quizID := r.PathValue("id")
	if quizID == "" {
		Error(w, http.StatusBadRequest, "missing quiz id")
		return
	}

	quiz, err := h.quizRepo.GetQuizByIDForInstructor(r.Context(), quizID, claims.UserID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) || errors.Is(err, db.ErrQuizNotFound) {
			Error(w, http.StatusNotFound, "quiz not found")
			return
		}
		if errors.Is(err, db.ErrForbidden) {
			Error(w, http.StatusForbidden, "forbidden: access denied")
			return
		}
		Error(w, http.StatusInternalServerError, "failed to retrieve quiz")
		return
	}

	JSON(w, http.StatusOK, quiz)
}

// UpdateQuiz replaces an unlaunched quiz owned by the authenticated instructor.
func (h *QuizHandler) UpdateQuiz(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	quizID := strings.TrimSpace(r.PathValue("id"))
	if quizID == "" {
		Error(w, http.StatusBadRequest, "missing quiz id")
		return
	}
	var req models.CreateQuizRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, http.StatusBadRequest, "invalid json request body")
		return
	}
	if err := normalizeQuizRequest(&req, false); err != nil {
		Error(w, http.StatusBadRequest, err.Error())
		return
	}

	quiz, err := h.quizRepo.UpdateQuiz(r.Context(), quizID, claims.UserID, req)
	switch {
	case errors.Is(err, db.ErrQuizNotFound), errors.Is(err, db.ErrNotFound):
		Error(w, http.StatusNotFound, "quiz not found")
		return
	case errors.Is(err, db.ErrForbidden):
		Error(w, http.StatusForbidden, "forbidden: access denied")
		return
	case errors.Is(err, db.ErrQuizAlreadyLaunched):
		Error(w, http.StatusConflict, "This quiz has already been launched and cannot be edited directly. Duplicate it to make an editable copy.")
		return
	case err != nil:
		Error(w, http.StatusInternalServerError, "failed to update quiz")
		return
	}
	JSON(w, http.StatusOK, quiz)
}

// DuplicateQuiz creates a fresh editable copy of an instructor-owned quiz.
func (h *QuizHandler) DuplicateQuiz(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	quizID := strings.TrimSpace(r.PathValue("id"))
	quiz, err := h.quizRepo.DuplicateQuiz(r.Context(), quizID, claims.UserID)
	switch {
	case errors.Is(err, db.ErrQuizNotFound):
		Error(w, http.StatusNotFound, "quiz not found")
		return
	case errors.Is(err, db.ErrForbidden):
		Error(w, http.StatusForbidden, "forbidden: access denied")
		return
	case err != nil:
		Error(w, http.StatusInternalServerError, "failed to duplicate quiz")
		return
	}
	JSON(w, http.StatusCreated, quiz)
}

// DeleteQuiz deletes a quiz owned by the authenticated instructor.
func (h *QuizHandler) DeleteQuiz(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	quizID := r.PathValue("id")
	if quizID == "" {
		Error(w, http.StatusBadRequest, "missing quiz id")
		return
	}

	err := h.quizRepo.DeleteQuiz(r.Context(), quizID, claims.UserID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			Error(w, http.StatusNotFound, "quiz not found")
			return
		}
		if errors.Is(err, db.ErrForbidden) {
			Error(w, http.StatusForbidden, "forbidden: access denied")
			return
		}
		if errors.Is(err, db.ErrQuizAlreadyLaunched) {
			Error(w, http.StatusConflict, "This quiz has already been launched and cannot be deleted.")
			return
		}
		Error(w, http.StatusInternalServerError, "failed to delete quiz")
		return
	}

	JSON(w, http.StatusOK, map[string]string{"message": "quiz deleted"})
}

func normalizeQuizRequest(req *models.CreateQuizRequest, allowDefaults bool) error {
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	if req.Title == "" {
		return errors.New("quiz title is required")
	}
	if len(req.Questions) == 0 {
		return errors.New("at least one question is required")
	}
	for questionIndex := range req.Questions {
		question := &req.Questions[questionIndex]
		question.QuestionText = strings.TrimSpace(question.QuestionText)
		if question.QuestionText == "" {
			return fmt.Errorf("question %d text cannot be empty", questionIndex+1)
		}
		if len(question.Options) < 2 {
			return fmt.Errorf("question %d must have at least 2 options", questionIndex+1)
		}
		question.QuestionType = strings.TrimSpace(question.QuestionType)
		if question.QuestionType == "" {
			question.QuestionType = "MULTIPLE_CHOICE"
		}
		if question.TimeLimitSec <= 0 {
			if !allowDefaults {
				return fmt.Errorf("question %d time limit must be positive", questionIndex+1)
			}
			question.TimeLimitSec = 30
		}
		if question.Points <= 0 {
			if !allowDefaults {
				return fmt.Errorf("question %d points must be positive", questionIndex+1)
			}
			question.Points = 1000
		}
		correctCount := 0
		for optionIndex := range question.Options {
			option := &question.Options[optionIndex]
			option.OptionText = strings.TrimSpace(option.OptionText)
			if option.OptionText == "" {
				return fmt.Errorf("question %d option %d text cannot be empty", questionIndex+1, optionIndex+1)
			}
			if option.IsCorrect {
				correctCount++
			}
		}
		if question.QuestionType == "POLL" {
			for optionIndex := range question.Options {
				question.Options[optionIndex].IsCorrect = false
			}
		} else if correctCount != 1 {
			return fmt.Errorf("question %d must have exactly one correct option", questionIndex+1)
		}
	}
	return nil
}
