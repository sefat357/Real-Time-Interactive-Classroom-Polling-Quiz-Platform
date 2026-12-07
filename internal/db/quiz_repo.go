package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

var (
	// ErrForbidden indicates the user is not authorized to access or modify the entity.
	ErrForbidden           = errors.New("forbidden")
	ErrQuizNotFound        = errors.New("quiz not found")
	ErrQuizAlreadyLaunched = errors.New("quiz has already been launched")
)

// QuizRepo provides database operations for quizzes, questions, and options.
type QuizRepo struct {
	db *sql.DB
}

// NewQuizRepo creates a new QuizRepo.
func NewQuizRepo(db *sql.DB) *QuizRepo {
	return &QuizRepo{db: db}
}

// CreateQuiz inserts a quiz with its questions and options inside an atomic transaction.
func (r *QuizRepo) CreateQuiz(ctx context.Context, quiz *models.Quiz) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	if quiz.ID == "" {
		quiz.ID = uuid.NewString()
	}

	quizQuery := `
		INSERT INTO quizzes (id, instructor_id, title, description, created_at)
		VALUES (?, ?, ?, ?, ?)
	`
	_, err = tx.ExecContext(ctx, quizQuery, quiz.ID, quiz.InstructorID, quiz.Title, quiz.Description, quiz.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to insert quiz: %w", err)
	}

	questionQuery := `
		INSERT INTO questions (id, quiz_id, question_text, question_type, time_limit_sec, points, order_index)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	optionQuery := `
		INSERT INTO options (id, question_id, option_text, is_correct, order_index)
		VALUES (?, ?, ?, ?, ?)
	`

	for qIdx, question := range quiz.Questions {
		if question.ID == "" {
			question.ID = uuid.NewString()
		}
		question.QuizID = quiz.ID
		question.OrderIndex = qIdx

		if question.QuestionType == "" {
			question.QuestionType = "MULTIPLE_CHOICE"
		}
		if question.TimeLimitSec <= 0 {
			question.TimeLimitSec = 30
		}
		if question.Points <= 0 {
			question.Points = 1000
		}

		_, err = tx.ExecContext(ctx, questionQuery,
			question.ID,
			question.QuizID,
			question.QuestionText,
			question.QuestionType,
			question.TimeLimitSec,
			question.Points,
			question.OrderIndex,
		)
		if err != nil {
			return fmt.Errorf("failed to insert question %d: %w", qIdx, err)
		}

		for oIdx, option := range question.Options {
			if option.ID == "" {
				option.ID = uuid.NewString()
			}
			option.QuestionID = question.ID
			option.OrderIndex = oIdx

			_, err = tx.ExecContext(ctx, optionQuery,
				option.ID,
				option.QuestionID,
				option.OptionText,
				option.IsCorrect,
				option.OrderIndex,
			)
			if err != nil {
				return fmt.Errorf("failed to insert option %d for question %d: %w", oIdx, qIdx, err)
			}
			question.Options[oIdx] = option
		}
		quiz.Questions[qIdx] = question
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit quiz transaction: %w", err)
	}

	quiz.QuestionCount = len(quiz.Questions)
	return nil
}

// GetQuizzesByInstructorID retrieves all quizzes owned by an instructor.
func (r *QuizRepo) GetQuizzesByInstructorID(ctx context.Context, instructorID string) ([]models.Quiz, error) {
	query := `
		SELECT q.id, q.instructor_id, q.title, COALESCE(q.description, ''), q.created_at,
			COUNT(DISTINCT ques.id) as question_count,
			(SELECT COUNT(*) FROM sessions s WHERE s.quiz_id = q.id) as session_count
		FROM quizzes q
		LEFT JOIN questions ques ON q.id = ques.quiz_id
		WHERE q.instructor_id = ?
		GROUP BY q.id
		ORDER BY q.created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, instructorID)
	if err != nil {
		return nil, fmt.Errorf("failed to query quizzes: %w", err)
	}
	defer rows.Close()

	quizzes := make([]models.Quiz, 0)
	for rows.Next() {
		var q models.Quiz
		if err := rows.Scan(&q.ID, &q.InstructorID, &q.Title, &q.Description, &q.CreatedAt, &q.QuestionCount, &q.SessionCount); err != nil {
			return nil, fmt.Errorf("failed to scan quiz: %w", err)
		}
		q.CanEdit = q.SessionCount == 0
		quizzes = append(quizzes, q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during quiz rows iteration: %w", err)
	}
	return quizzes, nil
}

// GetQuizByID retrieves a full quiz by ID, including its ordered questions and options.
func (r *QuizRepo) GetQuizByID(ctx context.Context, id string) (*models.Quiz, error) {
	quizQuery := `
		SELECT q.id, q.instructor_id, q.title, COALESCE(q.description, ''), q.created_at,
			(SELECT COUNT(*) FROM sessions s WHERE s.quiz_id = q.id)
		FROM quizzes q
		WHERE q.id = ?
	`
	var quiz models.Quiz
	err := r.db.QueryRowContext(ctx, quizQuery, id).Scan(
		&quiz.ID,
		&quiz.InstructorID,
		&quiz.Title,
		&quiz.Description,
		&quiz.CreatedAt,
		&quiz.SessionCount,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to query quiz: %w", err)
	}

	// Fetch questions ordered by order_index
	questionQuery := `
		SELECT id, quiz_id, question_text, question_type, time_limit_sec, points, order_index
		FROM questions
		WHERE quiz_id = ?
		ORDER BY order_index ASC
	`
	qRows, err := r.db.QueryContext(ctx, questionQuery, quiz.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to query questions: %w", err)
	}
	defer qRows.Close()

	questionMap := make(map[string]*models.Question)
	questions := make([]models.Question, 0)

	for qRows.Next() {
		var q models.Question
		if err := qRows.Scan(
			&q.ID,
			&q.QuizID,
			&q.QuestionText,
			&q.QuestionType,
			&q.TimeLimitSec,
			&q.Points,
			&q.OrderIndex,
		); err != nil {
			return nil, fmt.Errorf("failed to scan question: %w", err)
		}
		q.Options = make([]models.Option, 0)
		questions = append(questions, q)
	}
	if err := qRows.Err(); err != nil {
		return nil, fmt.Errorf("error during question rows iteration: %w", err)
	}

	// Link pointers in order
	for i := range questions {
		questionMap[questions[i].ID] = &questions[i]
	}

	// Fetch options for all questions in this quiz
	optionQuery := `
		SELECT o.id, o.question_id, o.option_text, o.is_correct, o.order_index
		FROM options o
		JOIN questions q ON o.question_id = q.id
		WHERE q.quiz_id = ?
		ORDER BY o.question_id, o.order_index ASC
	`
	oRows, err := r.db.QueryContext(ctx, optionQuery, quiz.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to query options: %w", err)
	}
	defer oRows.Close()

	for oRows.Next() {
		var opt models.Option
		if err := oRows.Scan(
			&opt.ID,
			&opt.QuestionID,
			&opt.OptionText,
			&opt.IsCorrect,
			&opt.OrderIndex,
		); err != nil {
			return nil, fmt.Errorf("failed to scan option: %w", err)
		}
		if qPtr, exists := questionMap[opt.QuestionID]; exists {
			qPtr.Options = append(qPtr.Options, opt)
		}
	}
	if err := oRows.Err(); err != nil {
		return nil, fmt.Errorf("error during option rows iteration: %w", err)
	}

	quiz.Questions = questions
	quiz.QuestionCount = len(questions)
	quiz.CanEdit = quiz.SessionCount == 0
	return &quiz, nil
}

// GetQuizByIDForInstructor retrieves a full quiz only when owned by instructorID.
func (r *QuizRepo) GetQuizByIDForInstructor(ctx context.Context, quizID, instructorID string) (*models.Quiz, error) {
	quiz, err := r.GetQuizByID(ctx, quizID)
	if err != nil {
		return nil, err
	}
	if quiz.InstructorID != instructorID {
		return nil, ErrForbidden
	}
	return quiz, nil
}

// UpdateQuiz atomically replaces an unlaunched quiz and its question/option tree.
func (r *QuizRepo) UpdateQuiz(ctx context.Context, quizID, instructorID string, req models.CreateQuizRequest) (*models.Quiz, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin quiz update transaction: %w", err)
	}
	defer tx.Rollback()

	var ownerID string
	if err := tx.QueryRowContext(ctx, `SELECT instructor_id FROM quizzes WHERE id = ?`, quizID).Scan(&ownerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrQuizNotFound
		}
		return nil, fmt.Errorf("failed to find quiz: %w", err)
	}
	if ownerID != instructorID {
		return nil, ErrForbidden
	}
	var sessionCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE quiz_id = ?`, quizID).Scan(&sessionCount); err != nil {
		return nil, fmt.Errorf("failed to count quiz sessions: %w", err)
	}
	if sessionCount > 0 {
		return nil, ErrQuizAlreadyLaunched
	}

	if _, err := tx.ExecContext(ctx, `UPDATE quizzes SET title = ?, description = ? WHERE id = ? AND instructor_id = ?`,
		req.Title, req.Description, quizID, instructorID); err != nil {
		return nil, fmt.Errorf("failed to update quiz metadata: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM questions WHERE quiz_id = ?`, quizID); err != nil {
		return nil, fmt.Errorf("failed to replace quiz questions: %w", err)
	}
	quiz := &models.Quiz{
		ID: quizID, InstructorID: instructorID, Title: req.Title, Description: req.Description,
		QuestionCount: len(req.Questions), SessionCount: 0, CanEdit: true, Questions: make([]models.Question, 0, len(req.Questions)),
	}
	for _, questionRequest := range req.Questions {
		question := models.Question{
			ID:           uuid.NewString(),
			QuestionText: questionRequest.QuestionText,
			QuestionType: questionRequest.QuestionType,
			TimeLimitSec: questionRequest.TimeLimitSec,
			Points:       questionRequest.Points,
			Options:      make([]models.Option, 0, len(questionRequest.Options)),
		}
		for _, optionRequest := range questionRequest.Options {
			question.Options = append(question.Options, models.Option{
				ID:         uuid.NewString(),
				OptionText: optionRequest.OptionText,
				IsCorrect:  optionRequest.IsCorrect,
			})
		}
		quiz.Questions = append(quiz.Questions, question)
	}
	if err := insertQuizQuestions(ctx, tx, quiz); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit quiz update: %w", err)
	}
	return r.GetQuizByID(ctx, quizID)
}

// DuplicateQuiz creates a fresh editable copy of an instructor-owned quiz.
func (r *QuizRepo) DuplicateQuiz(ctx context.Context, quizID, instructorID string) (*models.Quiz, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin quiz duplicate transaction: %w", err)
	}
	defer tx.Rollback()

	var title, description string
	if err := tx.QueryRowContext(ctx, `SELECT title, COALESCE(description, '') FROM quizzes WHERE id = ? AND instructor_id = ?`, quizID, instructorID).Scan(&title, &description); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM quizzes WHERE id = ?)`, quizID).Scan(&exists); err != nil {
				return nil, fmt.Errorf("failed to check quiz ownership: %w", err)
			}
			if exists {
				return nil, ErrForbidden
			}
			return nil, ErrQuizNotFound
		}
		return nil, fmt.Errorf("failed to load quiz for duplication: %w", err)
	}

	copyQuiz := &models.Quiz{
		ID: uuid.NewString(), InstructorID: instructorID, Title: title + " (Copy)", Description: description,
		CreatedAt: time.Now().UTC(), CanEdit: true, Questions: make([]models.Question, 0),
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, question_text, question_type, time_limit_sec, points
		FROM questions WHERE quiz_id = ? ORDER BY order_index`, quizID)
	if err != nil {
		return nil, fmt.Errorf("failed to load questions for duplication: %w", err)
	}
	sourceQuestionIDs := make([]string, 0)
	for rows.Next() {
		var q models.Question
		var sourceQuestionID string
		if err := rows.Scan(&sourceQuestionID, &q.QuestionText, &q.QuestionType, &q.TimeLimitSec, &q.Points); err != nil {
			rows.Close()
			return nil, fmt.Errorf("failed to scan question for duplication: %w", err)
		}
		q.ID = uuid.NewString()
		q.Options = make([]models.Option, 0)
		sourceQuestionIDs = append(sourceQuestionIDs, sourceQuestionID)
		copyQuiz.Questions = append(copyQuiz.Questions, q)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("failed to iterate questions for duplication: %w", err)
	}
	rows.Close()

	for qIdx := range copyQuiz.Questions {
		optionRows, err := tx.QueryContext(ctx, `
			SELECT option_text, is_correct FROM options
			WHERE question_id = ?
			ORDER BY order_index`, sourceQuestionIDs[qIdx])
		if err != nil {
			return nil, fmt.Errorf("failed to load options for duplication: %w", err)
		}
		for optionRows.Next() {
			var option models.Option
			if err := optionRows.Scan(&option.OptionText, &option.IsCorrect); err != nil {
				optionRows.Close()
				return nil, fmt.Errorf("failed to scan option for duplication: %w", err)
			}
			option.ID = uuid.NewString()
			option.OrderIndex = len(copyQuiz.Questions[qIdx].Options)
			copyQuiz.Questions[qIdx].Options = append(copyQuiz.Questions[qIdx].Options, option)
		}
		if err := optionRows.Err(); err != nil {
			optionRows.Close()
			return nil, fmt.Errorf("failed to iterate options for duplication: %w", err)
		}
		optionRows.Close()
	}
	copyQuiz.QuestionCount = len(copyQuiz.Questions)
	if _, err := tx.ExecContext(ctx, `INSERT INTO quizzes (id, instructor_id, title, description, created_at) VALUES (?, ?, ?, ?, ?)`,
		copyQuiz.ID, copyQuiz.InstructorID, copyQuiz.Title, copyQuiz.Description, copyQuiz.CreatedAt); err != nil {
		return nil, fmt.Errorf("failed to insert duplicated quiz: %w", err)
	}
	if err := insertQuizQuestions(ctx, tx, copyQuiz); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit quiz duplicate: %w", err)
	}
	return r.GetQuizByID(ctx, copyQuiz.ID)
}

func insertQuizQuestions(ctx context.Context, tx *sql.Tx, quiz *models.Quiz) error {
	for qIdx := range quiz.Questions {
		question := &quiz.Questions[qIdx]
		question.QuizID = quiz.ID
		question.OrderIndex = qIdx
		if question.ID == "" {
			question.ID = uuid.NewString()
		}
		if question.QuestionType == "" {
			question.QuestionType = "MULTIPLE_CHOICE"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO questions (id, quiz_id, question_text, question_type, time_limit_sec, points, order_index) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			question.ID, quiz.ID, question.QuestionText, question.QuestionType, question.TimeLimitSec, question.Points, qIdx); err != nil {
			return fmt.Errorf("failed to insert question %d: %w", qIdx, err)
		}
		for optionIndex := range question.Options {
			option := &question.Options[optionIndex]
			option.QuestionID = question.ID
			option.OrderIndex = optionIndex
			if option.ID == "" {
				option.ID = uuid.NewString()
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO options (id, question_id, option_text, is_correct, order_index) VALUES (?, ?, ?, ?, ?)`,
				option.ID, question.ID, option.OptionText, option.IsCorrect, optionIndex); err != nil {
				return fmt.Errorf("failed to insert option %d for question %d: %w", optionIndex, qIdx, err)
			}
		}
	}
	return nil
}

// DeleteQuiz deletes a quiz verifying that it belongs to the given instructorID.
func (r *QuizRepo) DeleteQuiz(ctx context.Context, id string, instructorID string) error {
	var ownerID string
	err := r.db.QueryRowContext(ctx, "SELECT instructor_id FROM quizzes WHERE id = ?", id).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("failed to find quiz: %w", err)
	}

	if ownerID != instructorID {
		return ErrForbidden
	}
	var sessionCount int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE quiz_id = ?`, id).Scan(&sessionCount); err != nil {
		return fmt.Errorf("failed to count quiz sessions before delete: %w", err)
	}
	if sessionCount > 0 {
		return ErrQuizAlreadyLaunched
	}

	res, err := r.db.ExecContext(ctx, "DELETE FROM quizzes WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete quiz: %w", err)
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
