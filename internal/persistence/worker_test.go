package persistence_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/persistence"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

func TestAsyncWorkerConcurrentBatchAndShutdownFlush(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tempDir, "worker_test.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer database.Close()

	// Seed parent user, quiz, question, options, and session to satisfy foreign keys
	userID := uuid.NewString()
	quizID := uuid.NewString()
	questionID := uuid.NewString()
	optionID := uuid.NewString()
	sessionID := uuid.NewString()

	userRepo := db.NewUserRepo(database)
	if err := userRepo.CreateUser(context.Background(), &models.User{
		ID:           userID,
		Name:         "Prof. Async",
		Email:        "async@sust.edu",
		PasswordHash: "hashed",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create user: %v", err)
	}

	quizRepo := db.NewQuizRepo(database)
	if err := quizRepo.CreateQuiz(context.Background(), &models.Quiz{
		ID:           quizID,
		InstructorID: userID,
		Title:        "Async Persistence Quiz",
		CreatedAt:    time.Now().UTC(),
		Questions: []models.Question{
			{
				ID:           questionID,
				QuestionText: "Does WAL allow concurrent reads?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 30,
				Points:       1000,
				Options: []models.Option{
					{ID: optionID, OptionText: "Yes", IsCorrect: true},
					{ID: uuid.NewString(), OptionText: "No", IsCorrect: false},
				},
			},
		},
	}); err != nil {
		t.Fatalf("create quiz: %v", err)
	}

	sessionRepo := db.NewSessionRepo(database)
	if err := sessionRepo.CreateSession(context.Background(), &models.Session{
		ID:           sessionID,
		QuizID:       quizID,
		InstructorID: userID,
		PIN:          "654321",
		Status:       ws.StatusLobby,
		StartedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	worker := persistence.NewAsyncWorker(database)
	var sink ws.PersistenceSink = worker

	const numResponses = 120 // > batch size 50 to exercise multi-batch flushing
	var wg sync.WaitGroup
	wg.Add(numResponses)
	for i := 0; i < numResponses; i++ {
		i := i
		go func() {
			defer wg.Done()
			opt := optionID
			sink.OnResponse(models.Response{
				ID:               uuid.NewString(),
				SessionID:        sessionID,
				QuestionID:       questionID,
				StudentID:        uuid.NewString(),
				StudentNickname:  "Student",
				SelectedOptionID: &opt,
				IsCorrect:        true,
				ResponseTimeMS:   250 + i,
				ScoreAwarded:     900,
				SubmittedAt:      time.Now().UTC(),
			})
		}()
	}
	wg.Wait()

	// Exercise Q&A upsert (insert -> upvote update -> mark answered)
	qaID := uuid.NewString()
	now := time.Now().UTC()
	sink.OnQAEvent(models.QAQuestion{
		ID:              qaID,
		SessionID:       sessionID,
		StudentID:       "stu-1",
		StudentNickname: "Ayesha",
		Content:         "What is batch size?",
		Upvotes:         1,
		IsAnswered:      false,
		CreatedAt:       now,
	})
	sink.OnQAEvent(models.QAQuestion{
		ID:              qaID,
		SessionID:       sessionID,
		StudentID:       "stu-1",
		StudentNickname: "Ayesha",
		Content:         "What is batch size?",
		Upvotes:         14,
		IsAnswered:      true,
		CreatedAt:       now,
	})

	// End session and flush
	sink.OnSessionEnd(ws.SessionEndSummary{
		SessionID: sessionID,
		QuizID:    quizID,
		PIN:       "654321",
		Status:    ws.StatusCompleted,
		EndedAt:   time.Now().UTC(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := worker.Shutdown(ctx); err != nil {
		t.Fatalf("worker shutdown failed: %v", err)
	}

	// Enqueue after Shutdown must be a safe non-blocking no-op
	sink.OnResponse(models.Response{
		ID:              uuid.NewString(),
		SessionID:       sessionID,
		QuestionID:      questionID,
		StudentID:       "late-student",
		StudentNickname: "Late",
	})

	// Verify all 120 responses persisted
	var respCount int
	if err := database.QueryRow("SELECT COUNT(*) FROM responses WHERE session_id = ?", sessionID).Scan(&respCount); err != nil {
		t.Fatalf("query responses count: %v", err)
	}
	if respCount != numResponses {
		t.Fatalf("expected %d responses in SQLite, got %d", numResponses, respCount)
	}

	// Verify Q&A upserted with latest upvotes=14 and is_answered=true
	var upvotes int
	var answered bool
	if err := database.QueryRow("SELECT upvotes, is_answered FROM qa_questions WHERE id = ?", qaID).Scan(&upvotes, &answered); err != nil {
		t.Fatalf("query qa_questions: %v", err)
	}
	if upvotes != 14 || !answered {
		t.Fatalf("expected upvotes=14 and is_answered=true, got upvotes=%d answered=%v", upvotes, answered)
	}

	// Verify session status updated to COMPLETED and ended_at populated
	var status string
	var endedAt sql.NullTime
	if err := database.QueryRow("SELECT status, ended_at FROM sessions WHERE id = ?", sessionID).Scan(&status, &endedAt); err != nil {
		t.Fatalf("query sessions: %v", err)
	}
	if status != ws.StatusCompleted || !endedAt.Valid {
		t.Fatalf("expected session COMPLETED with non-null ended_at, got status=%q validEndedAt=%v", status, endedAt.Valid)
	}
}

func TestIdempotentMigrationAndParticipantPersistence(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "legacy.db")

	// Simulate an existing classroom.db prior to Problem #1 (no role column on users, no participants table)
	legacyDB, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	_, err = legacyDB.Exec(`
		CREATE TABLE users (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			email TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE sessions (
			id TEXT PRIMARY KEY,
			quiz_id TEXT NOT NULL,
			instructor_id TEXT NOT NULL,
			pin TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'LOBBY',
			started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			ended_at DATETIME
		);
		INSERT INTO users (id, name, email, password_hash)
		VALUES ('demo-prof-1', 'Demo Professor', 'demo@sust.edu', 'bcrypt-hash');
	`)
	legacyDB.Close()
	if err != nil {
		t.Fatalf("seed legacy db: %v", err)
	}

	// Running db.InitDB must upgrade users with role='instructor' and add participants.user_id idempotently
	database, err := db.InitDB(dbPath)
	if err != nil {
		t.Fatalf("upgrade legacy db via InitDB: %v", err)
	}
	defer database.Close()

	userRepo := db.NewUserRepo(database)
	demoUser, err := userRepo.GetUserByEmail(context.Background(), "demo@sust.edu")
	if err != nil {
		t.Fatalf("load upgraded demo professor: %v", err)
	}
	if demoUser.Role != models.RoleInstructor {
		t.Fatalf("expected legacy demo user role='instructor', got %q", demoUser.Role)
	}

	columns, err := database.Query("PRAGMA table_info(sessions)")
	if err != nil {
		t.Fatalf("inspect upgraded sessions table: %v", err)
	}
	defer columns.Close()
	answersRevealedColumnFound := false
	for columns.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := columns.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan upgraded session column: %v", err)
		}
		if name == "answers_revealed" {
			answersRevealedColumnFound = true
			if notNull != 1 || defaultValue.String != "0" {
				t.Fatalf("expected answers_revealed NOT NULL DEFAULT 0, got notnull=%d default=%q", notNull, defaultValue.String)
			}
		}
	}
	if err := columns.Err(); err != nil {
		t.Fatalf("iterate upgraded session columns: %v", err)
	}
	if !answersRevealedColumnFound {
		t.Fatal("expected migration to add sessions.answers_revealed")
	}
}
