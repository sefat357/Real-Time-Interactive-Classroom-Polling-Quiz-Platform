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
