package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

var (
	ErrSessionActive       = errors.New("session is still in progress")
	ErrParticipantNotFound = errors.New("participant not found in session")
)

// SessionRepo provides database operations for live quiz sessions.
type SessionRepo struct {
	db *sql.DB
}

// NewSessionRepo creates a new SessionRepo.
func NewSessionRepo(db *sql.DB) *SessionRepo {
	return &SessionRepo{db: db}
}

// CreateSession inserts a new live session row into SQLite.
func (r *SessionRepo) CreateSession(ctx context.Context, session *models.Session) error {
	query := `
		INSERT INTO sessions (id, quiz_id, instructor_id, pin, status, started_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		session.ID,
		session.QuizID,
		session.InstructorID,
		session.PIN,
		session.Status,
		session.StartedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to insert session: %w", err)
	}
	return nil
}

// GetSessionByID retrieves a session by its UUID.
func (r *SessionRepo) GetSessionByID(ctx context.Context, id string) (*models.Session, error) {
	query := `
		SELECT id, quiz_id, instructor_id, pin, status, answers_revealed, started_at, ended_at
		FROM sessions
		WHERE id = ?
	`
	var s models.Session
	var endedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&s.ID,
		&s.QuizID,
		&s.InstructorID,
		&s.PIN,
		&s.Status,
		&s.AnswersRevealed,
		&s.StartedAt,
		&endedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	if endedAt.Valid {
		t := endedAt.Time
		s.EndedAt = &t
	}
	return &s, nil
}

// UpdateSessionStatus updates a session's status and optionally sets ended_at.
func (r *SessionRepo) UpdateSessionStatus(ctx context.Context, id, status string, endedAt *time.Time) error {
	query := `
		UPDATE sessions
		SET status = ?, ended_at = ?
		WHERE id = ?
	`
	_, err := r.db.ExecContext(ctx, query, status, endedAt, id)
	if err != nil {
		return fmt.Errorf("failed to update session status: %w", err)
	}
	return nil
}

// ListSessionsByInstructor returns all sessions owned by an instructor joined with quiz title, newest first.
func (r *SessionRepo) ListSessionsByInstructor(ctx context.Context, instructorID string) ([]models.SessionListItem, error) {
	query := `
		SELECT s.id, s.quiz_id, q.title, s.instructor_id, s.pin, s.status, s.answers_revealed, s.started_at, s.ended_at
		FROM sessions s
		JOIN quizzes q ON s.quiz_id = q.id
		WHERE s.instructor_id = ?
		ORDER BY s.started_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, instructorID)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer rows.Close()

	items := make([]models.SessionListItem, 0)
	for rows.Next() {
		var item models.SessionListItem
		var endedAt sql.NullTime
		if err := rows.Scan(
			&item.ID,
			&item.QuizID,
			&item.QuizTitle,
			&item.InstructorID,
			&item.PIN,
			&item.Status,
			&item.AnswersRevealed,
			&item.StartedAt,
			&endedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan session item: %w", err)
		}
		if endedAt.Valid {
			t := endedAt.Time
			item.EndedAt = &t
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating session rows: %w", err)
	}
	return items, nil
}

// GetStudentSessionHistory returns sessions joined by a specific authenticated student user_id, newest first.
func (r *SessionRepo) GetStudentSessionHistory(ctx context.Context, userID string) ([]models.StudentSessionHistoryItem, error) {
	query := `
		WITH participant_totals AS (
			SELECT p.session_id, p.client_id, p.user_id, p.nickname, p.joined_at,
				COALESCE(SUM(resp.score_awarded), p.score, 0) AS total_score
			FROM participants p
			LEFT JOIN responses resp ON resp.session_id = p.session_id AND resp.student_id = p.client_id
			GROUP BY p.session_id, p.client_id
		), ranked_participants AS (
			SELECT session_id, client_id, user_id, nickname, joined_at, total_score,
				RANK() OVER (PARTITION BY session_id ORDER BY total_score DESC) AS session_rank
			FROM participant_totals
		)
		SELECT
			s.id,
			q.title,
			s.pin,
			p.joined_at,
			p.total_score,
			s.status,
			s.answers_revealed,
			p.session_rank
		FROM ranked_participants p
		JOIN sessions s ON p.session_id = s.id
		JOIN quizzes q ON s.quiz_id = q.id
		WHERE p.user_id = ?
		ORDER BY p.joined_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query student session history: %w", err)
	}
	defer rows.Close()

	items := make([]models.StudentSessionHistoryItem, 0)
	for rows.Next() {
		var item models.StudentSessionHistoryItem
		if err := rows.Scan(
			&item.SessionID,
			&item.QuizTitle,
			&item.PIN,
			&item.JoinedAt,
			&item.Score,
			&item.Status,
			&item.AnswersRevealed,
			&item.Rank,
		); err != nil {
			return nil, fmt.Errorf("failed to scan student session history item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating student session history rows: %w", err)
	}
	return items, nil
}

// SetSessionAnswersRevealed updates visibility only for an ended session owned by instructorID.
func (r *SessionRepo) SetSessionAnswersRevealed(ctx context.Context, sessionID, instructorID string, revealed bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin session reveal transaction: %w", err)
	}
	defer tx.Rollback()

	var ownerID, status string
	if err := tx.QueryRowContext(ctx, `SELECT instructor_id, status FROM sessions WHERE id = ?`, sessionID).Scan(&ownerID, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("failed to load session for reveal: %w", err)
	}
	if ownerID != instructorID {
		return ErrForbidden
	}
	if status != "COMPLETED" && status != "ENDED" {
		return ErrSessionActive
	}

	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET answers_revealed = ? WHERE id = ? AND instructor_id = ?`, revealed, sessionID, instructorID); err != nil {
		return fmt.Errorf("failed to update session reveal state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit session reveal state: %w", err)
	}
	return nil
}

// GetSessionReview returns ordered answer key, response counts, and optionally one participant's answers.
func (r *SessionRepo) GetSessionReview(ctx context.Context, sessionID, userID, participantID string) (*models.SessionReview, error) {
	review := &models.SessionReview{Questions: make([]models.SessionReviewQuestion, 0)}
	err := r.db.QueryRowContext(ctx, `
		SELECT s.id, q.title, s.status, s.answers_revealed
		FROM sessions s
		JOIN quizzes q ON q.id = s.quiz_id
		WHERE s.id = ?`, sessionID).Scan(
		&review.SessionID,
		&review.QuizTitle,
		&review.Status,
		&review.AnswersRevealed,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to load session review metadata: %w", err)
	}

	var clientID string
	if userID != "" {
		err := r.db.QueryRowContext(ctx, `
			SELECT client_id FROM participants
			WHERE session_id = ? AND user_id = ?
			ORDER BY joined_at LIMIT 1`, sessionID, userID).Scan(&clientID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("failed to resolve student participant: %w", err)
		}
	} else if participantID != "" {
		if strings.HasPrefix(participantID, "nickname:") {
			nickname := strings.TrimPrefix(participantID, "nickname:")
			err = r.db.QueryRowContext(ctx, `
				SELECT client_id FROM participants
				WHERE session_id = ? AND nickname = ?
				ORDER BY joined_at LIMIT 1`, sessionID, nickname).Scan(&clientID)
		} else {
			err = r.db.QueryRowContext(ctx, `
				SELECT client_id FROM participants
				WHERE session_id = ? AND (client_id = ? OR id = ?)
				ORDER BY joined_at LIMIT 1`, sessionID, participantID, participantID).Scan(&clientID)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("failed to resolve guest participant: %w", err)
		}
	}
	review.ParticipantMatched = clientID != ""

	questionRows, err := r.db.QueryContext(ctx, `
		SELECT q.id, q.question_text, q.question_type
		FROM questions q
		JOIN sessions s ON s.quiz_id = q.quiz_id
		WHERE s.id = ?
		ORDER BY q.order_index`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query session review questions: %w", err)
	}
	type questionInfo struct{ id, text, questionType string }
	questionList := make([]questionInfo, 0)
	for questionRows.Next() {
		var q questionInfo
		if err := questionRows.Scan(&q.id, &q.text, &q.questionType); err != nil {
			questionRows.Close()
			return nil, fmt.Errorf("failed to scan session review question: %w", err)
		}
		questionList = append(questionList, q)
	}
	if err := questionRows.Err(); err != nil {
		questionRows.Close()
		return nil, fmt.Errorf("failed to iterate session review questions: %w", err)
	}
	questionRows.Close()

	for _, item := range questionList {
		question := models.SessionReviewQuestion{
			QuestionID:   item.id,
			Text:         item.text,
			QuestionType: item.questionType,
			Options:      make([]models.SessionReviewOption, 0),
		}
		optionRows, err := r.db.QueryContext(ctx, `
			SELECT o.id, o.option_text, o.is_correct,
				(SELECT COUNT(*) FROM responses r
				 WHERE r.session_id = ? AND r.question_id = ? AND r.selected_option_id = o.id)
			FROM options o
			JOIN questions q ON q.id = o.question_id
			JOIN sessions s ON s.quiz_id = q.quiz_id
			WHERE s.id = ? AND q.id = ?
			ORDER BY o.order_index`, sessionID, item.id, sessionID, item.id)
		if err != nil {
			return nil, fmt.Errorf("failed to query session review options: %w", err)
		}
		optionIDs := make([]string, 0)
		for optionRows.Next() {
			var optionID, text string
			var correct bool
			var count int
			if err := optionRows.Scan(&optionID, &text, &correct, &count); err != nil {
				optionRows.Close()
				return nil, fmt.Errorf("failed to scan session review option: %w", err)
			}
			if correct {
				question.CorrectIndex = len(optionIDs)
			}
			optionIDs = append(optionIDs, optionID)
			question.Options = append(question.Options, models.SessionReviewOption{Text: text, Count: count})
		}
		if err := optionRows.Err(); err != nil {
			optionRows.Close()
			return nil, fmt.Errorf("failed to iterate session review options: %w", err)
		}
		optionRows.Close()

		if clientID != "" {
			var selectedID sql.NullString
			var isCorrect bool
			var points int
			err := r.db.QueryRowContext(ctx, `
				SELECT selected_option_id, is_correct, score_awarded
				FROM responses
				WHERE session_id = ? AND question_id = ? AND student_id = ?`,
				sessionID, item.id, clientID).Scan(&selectedID, &isCorrect, &points)
			if err == nil {
				question.IsCorrect = isCorrect
				question.PointsEarned = points
				if selectedID.Valid {
					for idx, optionID := range optionIDs {
						if optionID == selectedID.String {
							selectedIndex := idx
							question.SelectedOption = &selectedIndex
							break
						}
					}
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("failed to load participant answer: %w", err)
			}
		}
		review.Questions = append(review.Questions, question)
	}
	return review, nil
}
