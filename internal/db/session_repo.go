package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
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
		SELECT id, quiz_id, instructor_id, pin, status, started_at, ended_at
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
		SELECT s.id, s.quiz_id, q.title, s.instructor_id, s.pin, s.status, s.started_at, s.ended_at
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
