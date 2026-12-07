package reports

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

// QuestionBreakdown summarizes student performance on a single quiz question.
type QuestionBreakdown struct {
	OrderIndex        int
	QuestionID        string
	QuestionText      string
	QuestionType      string
	TimeLimitSec      int
	Points            int
	TotalResponses    int
	CorrectCount      int
	AccuracyPercent   float64
	AvgResponseTimeMS int
}

// StudentReportRow represents a single student's aggregated attendance and score row.
type StudentReportRow struct {
	Rank              int
	StudentNickname   string
	ClientID          string
	QuestionsAnswered int
	CorrectAnswers    int
	AccuracyPercent   float64
	TotalScore        int
	AvgResponseTimeMS int
}

// SessionReport aggregates complete post-session analytics for CSV and PDF generation.
type SessionReport struct {
	SessionID          string
	QuizID             string
	QuizTitle          string
	InstructorID       string
	PIN                string
	Status             string
	StartedAt          time.Time
	EndedAt            *time.Time
	TotalQuestions     int
	TotalParticipants  int
	TotalResponses     int
	OverallAccuracy    float64
	QuestionBreakdowns []QuestionBreakdown
	Leaderboard        []StudentReportRow
	QAItems            []models.QAQuestion
}

// Service builds aggregated post-session reports from SQLite.
type Service struct {
	db *sql.DB
}

// NewService creates a new reporting Service.
func NewService(database *sql.DB) *Service {
	return &Service{db: database}
}

// BuildSessionReport aggregates session metadata, question accuracy, student leaderboard,
// and Q&A logs from SQLite while enforcing instructor ownership.
func (s *Service) BuildSessionReport(ctx context.Context, sessionID, instructorID string) (*SessionReport, error) {
	const sessionQuery = `
		SELECT s.id, s.quiz_id, q.title, s.instructor_id, s.pin, s.status, s.started_at, s.ended_at
		FROM sessions s
		JOIN quizzes q ON s.quiz_id = q.id
		WHERE s.id = ?
	`

	var report SessionReport
	var endedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, sessionQuery, sessionID).Scan(
		&report.SessionID,
		&report.QuizID,
		&report.QuizTitle,
		&report.InstructorID,
		&report.PIN,
		&report.Status,
		&report.StartedAt,
		&endedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, db.ErrNotFound
		}
		return nil, fmt.Errorf("failed to load session for report: %w", err)
	}
	if endedAt.Valid {
		t := endedAt.Time
		report.EndedAt = &t
	}

	if report.InstructorID != instructorID {
		return nil, db.ErrForbidden
	}

	// Load ordered questions for this quiz
	const questionsQuery = `
		SELECT id, question_text, question_type, time_limit_sec, points, order_index
		FROM questions
		WHERE quiz_id = ?
		ORDER BY order_index ASC
	`
	qRows, err := s.db.QueryContext(ctx, questionsQuery, report.QuizID)
	if err != nil {
		return nil, fmt.Errorf("failed to query quiz questions: %w", err)
	}
	defer qRows.Close()

	type qAccum struct {
		breakdown QuestionBreakdown
		totalTime int64
	}
	qList := make([]*qAccum, 0)
	qMap := make(map[string]*qAccum)
	for qRows.Next() {
		var qb QuestionBreakdown
		if err := qRows.Scan(
			&qb.QuestionID,
			&qb.QuestionText,
			&qb.QuestionType,
			&qb.TimeLimitSec,
			&qb.Points,
			&qb.OrderIndex,
		); err != nil {
			return nil, fmt.Errorf("failed to scan question: %w", err)
		}
		acc := &qAccum{breakdown: qb}
		qList = append(qList, acc)
		qMap[qb.QuestionID] = acc
	}
	if err := qRows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating question rows: %w", err)
	}
	report.TotalQuestions = len(qList)

	// Load all student responses for this session
	const responsesQuery = `
		SELECT question_id, student_id, student_nickname, is_correct, response_time_ms, score_awarded
		FROM responses
		WHERE session_id = ?
		ORDER BY submitted_at ASC
	`
	rRows, err := s.db.QueryContext(ctx, responsesQuery, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query session responses: %w", err)
	}
	defer rRows.Close()

	type stuAccum struct {
		clientID          string
		nickname          string
		questionsAnswered int
		correctAnswers    int
		totalScore        int
		totalTimeMS       int64
	}
	stuMap := make(map[string]*stuAccum)
	totalCorrect := 0
	totalResponses := 0

	for rRows.Next() {
		var questionID, studentID, nickname string
		var isCorrect bool
		var respTimeMS, scoreAwarded int
		if err := rRows.Scan(&questionID, &studentID, &nickname, &isCorrect, &respTimeMS, &scoreAwarded); err != nil {
			return nil, fmt.Errorf("failed to scan response row: %w", err)
		}

		totalResponses++
		if isCorrect {
			totalCorrect++
		}

		if qa, ok := qMap[questionID]; ok {
			qa.breakdown.TotalResponses++
			if isCorrect {
				qa.breakdown.CorrectCount++
			}
			qa.totalTime += int64(respTimeMS)
		}

		sa, ok := stuMap[studentID]
		if !ok {
			sa = &stuAccum{
				clientID: studentID,
				nickname: nickname,
			}
			stuMap[studentID] = sa
		}
		if nickname != "" {
			sa.nickname = nickname
		}
		sa.questionsAnswered++
		if isCorrect {
			sa.correctAnswers++
		}
		sa.totalScore += scoreAwarded
		sa.totalTimeMS += int64(respTimeMS)
	}
	if err := rRows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating response rows: %w", err)
	}

	report.TotalResponses = totalResponses
	if totalResponses > 0 {
		report.OverallAccuracy = roundOneDecimal(float64(totalCorrect) * 100.0 / float64(totalResponses))
	}

	report.QuestionBreakdowns = make([]QuestionBreakdown, len(qList))
	for i, qa := range qList {
		if qa.breakdown.TotalResponses > 0 {
			qa.breakdown.AccuracyPercent = roundOneDecimal(float64(qa.breakdown.CorrectCount) * 100.0 / float64(qa.breakdown.TotalResponses))
			qa.breakdown.AvgResponseTimeMS = int(math.Round(float64(qa.totalTime) / float64(qa.breakdown.TotalResponses)))
		}
		report.QuestionBreakdowns[i] = qa.breakdown
	}

	leaderboard := make([]StudentReportRow, 0, len(stuMap))
	for _, sa := range stuMap {
		var acc float64
		var avgTime int
		if sa.questionsAnswered > 0 {
			acc = roundOneDecimal(float64(sa.correctAnswers) * 100.0 / float64(sa.questionsAnswered))
			avgTime = int(math.Round(float64(sa.totalTimeMS) / float64(sa.questionsAnswered)))
		}
		leaderboard = append(leaderboard, StudentReportRow{
			StudentNickname:   sa.nickname,
			ClientID:          sa.clientID,
			QuestionsAnswered: sa.questionsAnswered,
			CorrectAnswers:    sa.correctAnswers,
			AccuracyPercent:   acc,
			TotalScore:        sa.totalScore,
			AvgResponseTimeMS: avgTime,
		})
	}

	sort.Slice(leaderboard, func(i, j int) bool {
		if leaderboard[i].TotalScore != leaderboard[j].TotalScore {
			return leaderboard[i].TotalScore > leaderboard[j].TotalScore
		}
		if leaderboard[i].CorrectAnswers != leaderboard[j].CorrectAnswers {
			return leaderboard[i].CorrectAnswers > leaderboard[j].CorrectAnswers
		}
		if leaderboard[i].AvgResponseTimeMS != leaderboard[j].AvgResponseTimeMS {
			return leaderboard[i].AvgResponseTimeMS < leaderboard[j].AvgResponseTimeMS
		}
		if leaderboard[i].StudentNickname != leaderboard[j].StudentNickname {
			return leaderboard[i].StudentNickname < leaderboard[j].StudentNickname
		}
		return leaderboard[i].ClientID < leaderboard[j].ClientID
	})
	for i := range leaderboard {
		leaderboard[i].Rank = i + 1
	}
	report.Leaderboard = leaderboard
	report.TotalParticipants = len(leaderboard)

	// Load Q&A log
	const qaQuery = `
		SELECT id, session_id, student_id, student_nickname, content, upvotes, is_answered, created_at
		FROM qa_questions
		WHERE session_id = ?
		ORDER BY upvotes DESC, created_at ASC
	`
	qaRows, err := s.db.QueryContext(ctx, qaQuery, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query qa_questions: %w", err)
	}
	defer qaRows.Close()

	report.QAItems = make([]models.QAQuestion, 0)
	for qaRows.Next() {
		var item models.QAQuestion
		if err := qaRows.Scan(
			&item.ID,
			&item.SessionID,
			&item.StudentID,
			&item.StudentNickname,
			&item.Content,
			&item.Upvotes,
			&item.IsAnswered,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan qa row: %w", err)
		}
		report.QAItems = append(report.QAItems, item)
	}
	if err := qaRows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating qa rows: %w", err)
	}

	return &report, nil
}

func roundOneDecimal(v float64) float64 {
	return math.Round(v*10) / 10
}
