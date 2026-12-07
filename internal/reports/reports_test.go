package reports_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/persistence"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/reports"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

func TestReportsAggregationCSVAndPDF(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tempDir, "reports_test.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer database.Close()

	ctx := context.Background()
	ownerID := uuid.NewString()
	otherInstructorID := uuid.NewString()

	userRepo := db.NewUserRepo(database)
	for _, u := range []models.User{
		{ID: ownerID, Name: "Prof. Ada", Email: "ada@sust.edu", PasswordHash: "x", CreatedAt: time.Now().UTC()},
		{ID: otherInstructorID, Name: "Prof. Bob", Email: "bob@sust.edu", PasswordHash: "x", CreatedAt: time.Now().UTC()},
	} {
		uCopy := u
		if err := userRepo.CreateUser(ctx, &uCopy); err != nil {
			t.Fatalf("create user: %v", err)
		}
	}

	q1ID := uuid.NewString()
	q2ID := uuid.NewString()
	q1OptCorrect := uuid.NewString()
	q1OptWrong := uuid.NewString()
	q2OptCorrect := uuid.NewString()
	q2OptWrong := uuid.NewString()
	quizID := uuid.NewString()
	sessionID := uuid.NewString()

	quizRepo := db.NewQuizRepo(database)
	if err := quizRepo.CreateQuiz(ctx, &models.Quiz{
		ID:           quizID,
		InstructorID: ownerID,
		Title:        "Go Concurrency 🚀 Review",
		CreatedAt:    time.Now().UTC(),
		Questions: []models.Question{
			{
				ID:           q1ID,
				QuestionText: "Which statement protects shared maps? 🔐",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 20,
				Points:       1000,
				Options: []models.Option{
					{ID: q1OptCorrect, OptionText: "sync.RWMutex", IsCorrect: true},
					{ID: q1OptWrong, OptionText: "goto", IsCorrect: false},
				},
			},
			{
				ID:           q2ID,
				QuestionText: "What mode enables concurrent SQLite reads?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 20,
				Points:       1000,
				Options: []models.Option{
					{ID: q2OptCorrect, OptionText: "WAL", IsCorrect: true},
					{ID: q2OptWrong, OptionText: "ROLLBACK", IsCorrect: false},
				},
			},
		},
	}); err != nil {
		t.Fatalf("create quiz: %v", err)
	}

	sessionRepo := db.NewSessionRepo(database)
	if err := sessionRepo.CreateSession(ctx, &models.Session{
		ID:           sessionID,
		QuizID:       quizID,
		InstructorID: ownerID,
		PIN:          "246810",
		Status:       ws.StatusLobby,
		StartedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	worker := persistence.NewAsyncWorker(database)
	now := time.Now().UTC()

	// Student 1 (Ayesha): 2/2 correct, 1800 total score, avg 300ms
	worker.OnResponse(models.Response{
		ID: uuid.NewString(), SessionID: sessionID, QuestionID: q1ID,
		StudentID: "stu-ayesha", StudentNickname: "Ayesha 🎉", SelectedOptionID: &q1OptCorrect,
		IsCorrect: true, ResponseTimeMS: 200, ScoreAwarded: 950, SubmittedAt: now,
	})
	worker.OnResponse(models.Response{
		ID: uuid.NewString(), SessionID: sessionID, QuestionID: q2ID,
		StudentID: "stu-ayesha", StudentNickname: "Ayesha 🎉", SelectedOptionID: &q2OptCorrect,
		IsCorrect: true, ResponseTimeMS: 400, ScoreAwarded: 850, SubmittedAt: now,
	})

	// Student 2 (Rafiq): 1/2 correct, 700 total score, avg 600ms
	worker.OnResponse(models.Response{
		ID: uuid.NewString(), SessionID: sessionID, QuestionID: q1ID,
		StudentID: "stu-rafiq", StudentNickname: "Rafiq", SelectedOptionID: &q1OptWrong,
		IsCorrect: false, ResponseTimeMS: 700, ScoreAwarded: 0, SubmittedAt: now,
	})
	worker.OnResponse(models.Response{
		ID: uuid.NewString(), SessionID: sessionID, QuestionID: q2ID,
		StudentID: "stu-rafiq", StudentNickname: "Rafiq", SelectedOptionID: &q2OptCorrect,
		IsCorrect: true, ResponseTimeMS: 500, ScoreAwarded: 700, SubmittedAt: now,
	})

	worker.OnQAEvent(models.QAQuestion{
		ID: uuid.NewString(), SessionID: sessionID, StudentID: "stu-ayesha",
		StudentNickname: "Ayesha 🎉", Content: "Can we use WAL on SSD? 💡",
		Upvotes: 5, IsAnswered: true, CreatedAt: now,
	})

	worker.OnSessionEnd(ws.SessionEndSummary{
		SessionID: sessionID, QuizID: quizID, PIN: "246810", Status: ws.StatusCompleted, EndedAt: now,
	})
	if err := worker.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown worker: %v", err)
	}

	svc := reports.NewService(database)

	// Ownership isolation check
	if _, err := svc.BuildSessionReport(ctx, sessionID, otherInstructorID); !errors.Is(err, db.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-owner instructor, got %v", err)
	}
	if _, err := svc.BuildSessionReport(ctx, "missing-id", ownerID); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing session, got %v", err)
	}

	report, err := svc.BuildSessionReport(ctx, sessionID, ownerID)
	if err != nil {
		t.Fatalf("BuildSessionReport failed: %v", err)
	}

	if report.TotalParticipants != 2 || report.TotalResponses != 4 || report.OverallAccuracy != 75.0 {
		t.Fatalf("unexpected summary stats: participants=%d responses=%d acc=%.1f",
			report.TotalParticipants, report.TotalResponses, report.OverallAccuracy)
	}
	if len(report.QuestionBreakdowns) != 2 || report.QuestionBreakdowns[0].AccuracyPercent != 50.0 || report.QuestionBreakdowns[1].AccuracyPercent != 100.0 {
		t.Fatalf("unexpected question breakdowns: %+v", report.QuestionBreakdowns)
	}
	if len(report.QAItems) != 1 || report.QAItems[0].Upvotes != 5 || !report.QAItems[0].IsAnswered {
		t.Fatalf("unexpected QA items: %+v", report.QAItems)
	}

	// Verify CSV output
	csvBytes, err := reports.GenerateCSV(report)
	if err != nil {
		t.Fatalf("GenerateCSV failed: %v", err)
	}
	records, err := csv.NewReader(bytes.NewReader(csvBytes)).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV failed: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 CSV rows (header + 2 students), got %d", len(records))
	}
	expectedHeader := "Rank,Student_Nickname,Client_ID,Questions_Answered,Correct_Answers,Accuracy_Percent,Total_Score,Avg_Response_Time_Ms"
	if strings.Join(records[0], ",") != expectedHeader {
		t.Fatalf("unexpected CSV header: %v", records[0])
	}
	if records[1][0] != "1" || records[1][2] != "stu-ayesha" || records[1][3] != "2" || records[1][4] != "2" || records[1][5] != "100.0" || records[1][6] != "1800" || records[1][7] != "300" {
		t.Fatalf("unexpected Rank 1 CSV row: %v", records[1])
	}
	if records[2][0] != "2" || records[2][2] != "stu-rafiq" || records[2][4] != "1" || records[2][5] != "50.0" || records[2][6] != "700" || records[2][7] != "600" {
		t.Fatalf("unexpected Rank 2 CSV row: %v", records[2])
	}

	// Verify PDF output starts with %PDF- and handles Unicode cleanly
	pdfBytes, err := reports.GeneratePDF(report)
	if err != nil {
		t.Fatalf("GeneratePDF failed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected PDF magic header %%PDF-, got %q", string(pdfBytes[:min(len(pdfBytes), 12)]))
	}
}
