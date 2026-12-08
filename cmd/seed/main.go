package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/config"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

type demoAccount struct {
	Name     string
	Email    string
	Password string
	Role     string
}

func ensureUser(ctx context.Context, repo *db.UserRepo, acc demoAccount) (*models.User, bool, error) {
	existing, err := repo.GetUserByEmail(ctx, strings.ToLower(acc.Email))
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, db.ErrNotFound) {
		return nil, false, err
	}

	hash, err := auth.HashPassword(acc.Password)
	if err != nil {
		return nil, false, err
	}

	user := &models.User{
		ID:           uuid.NewString(),
		Name:         acc.Name,
		Email:        strings.ToLower(acc.Email),
		PasswordHash: hash,
		Role:         acc.Role,
		CreatedAt:    time.Now().UTC(),
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		return nil, false, err
	}
	return user, true, nil
}

func demoQuizzes(instructorID string) []models.Quiz {
	now := time.Now().UTC()
	return []models.Quiz{
		{
			InstructorID: instructorID,
			Title:        "Go Concurrency & Real-Time Systems",
			Description:  "Quick classroom check on goroutines, channels, and WebSocket room state.",
			CreatedAt:    now,
			Questions: []models.Question{
				{
					QuestionText: "Why does each live quiz Room serialize mutations inside a single event-loop goroutine?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "To eliminate data races on participant and tally maps", IsCorrect: true},
						{OptionText: "To disable TCP keep-alive pings", IsCorrect: false},
						{OptionText: "To bypass SQLite foreign keys", IsCorrect: false},
						{OptionText: "To avoid marshaling JSON frames", IsCorrect: false},
					},
				},
				{
					QuestionText: "Which goroutine is permitted to write directly to a client's Gorilla WebSocket connection?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "Any HTTP handler goroutine", IsCorrect: false},
						{OptionText: "Only Client.writePump via the buffered send channel", IsCorrect: true},
						{OptionText: "Only the SQLite async persistence worker", IsCorrect: false},
						{OptionText: "Client.readPump immediately after ReadMessage", IsCorrect: false},
					},
				},
				{
					QuestionText: "How does SQLite WAL mode help concurrent classroom quiz persistence?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "Readers do not block writers and writers do not block readers", IsCorrect: true},
						{OptionText: "It stores all tables strictly in browser localStorage", IsCorrect: false},
						{OptionText: "It automatically replicates tables across WebSocket peers", IsCorrect: false},
						{OptionText: "It removes the need for SQL transactions", IsCorrect: false},
					},
				},
				{
					QuestionText: "In speed-based scoring, what guarantees a student cannot forge a faster response time?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "Computing elapsed time strictly from the server's questionStartedAt timestamp", IsCorrect: true},
						{OptionText: "Trusting a response_time_ms field sent by the browser", IsCorrect: false},
						{OptionText: "Sorting leaderboard ranks alphabetically", IsCorrect: false},
						{OptionText: "Using client-side setInterval timers", IsCorrect: false},
					},
				},
				{
					QuestionText: "Live Poll: Which backend topic should we walk through next in class?",
					QuestionType: "POLL",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "Goroutine leak detection & graceful shutdown", IsCorrect: false},
						{OptionText: "WebSocket reconnection & idempotency", IsCorrect: false},
						{OptionText: "SQLite batching & WAL checkpoints", IsCorrect: false},
						{OptionText: "100-client load testing & p99 latency", IsCorrect: false},
					},
				},
			},
		},
		{
			InstructorID: instructorID,
			Title:        "HTTP, WebSockets & Classroom Architecture",
			Description:  "4-question warm-up mixing graded multiple-choice questions and a live pulse poll.",
			CreatedAt:    now.Add(time.Second),
			Questions: []models.Question{
				{
					QuestionText: "Which HTTP status code confirms a WebSocket protocol upgrade succeeded?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "200 OK", IsCorrect: false},
						{OptionText: "101 Switching Protocols", IsCorrect: true},
						{OptionText: "204 No Content", IsCorrect: false},
						{OptionText: "307 Temporary Redirect", IsCorrect: false},
					},
				},
				{
					QuestionText: "When a quiz has already been launched into a live session, how can an instructor modify it safely?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "Duplicate it into a fresh editable copy so historical reports stay accurate", IsCorrect: true},
						{OptionText: "Overwrite past student responses directly in SQLite", IsCorrect: false},
						{OptionText: "Delete the session PIN while students are reviewing", IsCorrect: false},
						{OptionText: "Disable JWT checks on PUT /api/quizzes/{id}", IsCorrect: false},
					},
				},
				{
					QuestionText: "Which status code is returned when a student requests an unrevealed session answer key?",
					QuestionType: "MULTIPLE_CHOICE",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "403 Forbidden", IsCorrect: true},
						{OptionText: "201 Created", IsCorrect: false},
						{OptionText: "302 Found", IsCorrect: false},
						{OptionText: "503 Service Unavailable", IsCorrect: false},
					},
				},
				{
					QuestionText: "Live Poll: How comfortable are you with today's pace?",
					QuestionType: "POLL",
					TimeLimitSec: 15,
					Points:       1000,
					Options: []models.Option{
						{OptionText: "Just right — ready for live coding", IsCorrect: false},
						{OptionText: "Slightly fast — one more example please", IsCorrect: false},
						{OptionText: "Too slow — let's jump to benchmarks", IsCorrect: false},
					},
				},
			},
		},
	}
}

func main() {
	cfg := config.LoadConfig()
	dbFlag := flag.String("db", cfg.DBPath, "SQLite database path (defaults to DB_PATH or ./data/classroom.db)")
	flag.Parse()

	database, err := db.InitDB(*dbFlag)
	if err != nil {
		log.Fatalf("failed to initialize database at %s: %v", *dbFlag, err)
	}
	defer func() {
		_, _ = database.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
		_ = database.Close()
	}()

	ctx := context.Background()
	userRepo := db.NewUserRepo(database)
	quizRepo := db.NewQuizRepo(database)

	instructorAcc := demoAccount{
		Name:     "Prof. Alan Turing",
		Email:    "instructor@classroom.local",
		Password: "Instructor123!",
		Role:     models.RoleInstructor,
	}
	studentAccs := []demoAccount{
		{
			Name:     "Ayesha Rahman",
			Email:    "ayesha@student.local",
			Password: "Student123!",
			Role:     models.RoleStudent,
		},
		{
			Name:     "Rafiq Hasan",
			Email:    "rafiq@student.local",
			Password: "Student123!",
			Role:     models.RoleStudent,
		},
	}

	instructor, instCreated, err := ensureUser(ctx, userRepo, instructorAcc)
	if err != nil {
		log.Fatalf("seed instructor failed: %v", err)
	}

	fmt.Printf("Seeded database: %s\n", *dbFlag)
	fmt.Println("=== Demo Accounts ===")
	printAcc := func(label string, acc demoAccount, created bool) {
		state := "existing"
		if created {
			state = "created"
		}
		fmt.Printf("- %-10s (%s): email=%s | password=%s\n", label, state, acc.Email, acc.Password)
	}
	printAcc("Instructor", instructorAcc, instCreated)

	for i, acc := range studentAccs {
		_, created, sErr := ensureUser(ctx, userRepo, acc)
		if sErr != nil {
			log.Fatalf("seed student %d failed: %v", i+1, sErr)
		}
		printAcc(fmt.Sprintf("Student %d", i+1), acc, created)
	}

	existingQuizzes, err := quizRepo.GetQuizzesByInstructorID(ctx, instructor.ID)
	if err != nil {
		log.Fatalf("list instructor quizzes failed: %v", err)
	}
	existingByTitle := make(map[string]models.Quiz, len(existingQuizzes))
	for _, q := range existingQuizzes {
		existingByTitle[q.Title] = q
	}

	fmt.Println("=== Demo Quizzes ===")
	for _, q := range demoQuizzes(instructor.ID) {
		if existing, ok := existingByTitle[q.Title]; ok {
			fmt.Printf("- Quiz (existing): %q (%d questions, id=%s)\n", existing.Title, existing.QuestionCount, existing.ID)
			continue
		}
		quizCopy := q
		if err := quizRepo.CreateQuiz(ctx, &quizCopy); err != nil {
			log.Fatalf("create demo quiz %q failed: %v", q.Title, err)
		}
		fmt.Printf("- Quiz (created):  %q (%d questions, id=%s)\n", quizCopy.Title, quizCopy.QuestionCount, quizCopy.ID)
	}
}
