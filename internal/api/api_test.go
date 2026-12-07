package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/api"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/persistence"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/reports"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

func setupTestApp(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")

	database, err := db.InitDB(dbPath)
	if err != nil {
		t.Fatalf("failed to init test database: %v", err)
	}

	userRepo := db.NewUserRepo(database)
	quizRepo := db.NewQuizRepo(database)
	sessionRepo := db.NewSessionRepo(database)
	tokenService := auth.NewTokenService("test-secret-key-123456789")
	reportService := reports.NewService(database)
	hub := ws.NewHub(ws.NoopSink{})

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})

	authHandler := api.NewAuthHandler(userRepo, tokenService)
	quizHandler := api.NewQuizHandler(quizRepo)
	sessionHandler := api.NewSessionHandler(quizRepo, sessionRepo, hub, "http://quiz.local:8080")
	reportHandler := api.NewReportHandler(reportService)
	wsHandler := ws.NewHandler(hub, tokenService)

	router := api.NewRouter(api.RouterConfig{
		AuthHandler:    authHandler,
		QuizHandler:    quizHandler,
		SessionHandler: sessionHandler,
		ReportHandler:  reportHandler,
		WSHandler:      wsHandler,
		TokenService:   tokenService,
	})

	return router, database
}

func TestHealthEndpoints(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /health, got %d", rec.Code)
	}

	apiReq := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	apiRec := httptest.NewRecorder()
	router.ServeHTTP(apiRec, apiReq)

	if apiRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/health, got %d", apiRec.Code)
	}
}

func TestAuthFlow(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	// 1. Successful Registration
	regPayload := models.RegisterRequest{
		Name:     "Prof. Alan Turing",
		Email:    "alan@sust.edu",
		Password: "securepassword123",
		Role:     models.RoleInstructor,
	}
	body, _ := json.Marshal(regPayload)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on register, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	var regRes models.AuthResponse
	if err := json.NewDecoder(rec.Body).Decode(&regRes); err != nil {
		t.Fatalf("failed to decode register response: %v", err)
	}
	if regRes.Token == "" {
		t.Fatalf("expected non-empty JWT token")
	}
	if regRes.User.Email != "alan@sust.edu" {
		t.Fatalf("expected email alan@sust.edu, got %s", regRes.User.Email)
	}
	if regRes.User.Role != models.RoleInstructor {
		t.Fatalf("expected role instructor, got %s", regRes.User.Role)
	}

	// 2. Duplicate Registration Rejection (409 Conflict)
	dupReq := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
	dupReq.Header.Set("Content-Type", "application/json")
	dupRec := httptest.NewRecorder()
	router.ServeHTTP(dupRec, dupReq)

	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on duplicate email, got %d", dupRec.Code)
	}

	// 3. Validation Edge Cases
	invalidCases := []struct {
		name     string
		payload  models.RegisterRequest
		expected int
	}{
		{"empty name", models.RegisterRequest{Name: "", Email: "test@example.com", Password: "password123", Role: models.RoleStudent}, http.StatusBadRequest},
		{"invalid email", models.RegisterRequest{Name: "Name", Email: "invalidemail", Password: "password123", Role: models.RoleStudent}, http.StatusBadRequest},
		{"short password", models.RegisterRequest{Name: "Name", Email: "short@example.com", Password: "1234567", Role: models.RoleStudent}, http.StatusBadRequest},
		{"invalid role", models.RegisterRequest{Name: "Name", Email: "role@example.com", Password: "password123", Role: "admin"}, http.StatusBadRequest},
		{"missing role", models.RegisterRequest{Name: "Name", Email: "norole@example.com", Password: "password123", Role: ""}, http.StatusBadRequest},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := json.Marshal(tc.payload)
			r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(b))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != tc.expected {
				t.Fatalf("expected status %d, got %d", tc.expected, w.Code)
			}
		})
	}

	// 4. Successful Login
	loginPayload := models.LoginRequest{
		Email:    "alan@sust.edu",
		Password: "securepassword123",
	}
	loginBody, _ := json.Marshal(loginPayload)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on login, got %d. Body: %s", loginRec.Code, loginRec.Body.String())
	}

	var loginRes models.AuthResponse
	if err := json.NewDecoder(loginRec.Body).Decode(&loginRes); err != nil {
		t.Fatalf("failed to decode login response: %v", err)
	}
	if loginRes.Token == "" {
		t.Fatalf("expected token in login response")
	}

	// 5. Invalid Password Rejection (401)
	badPwPayload := models.LoginRequest{
		Email:    "alan@sust.edu",
		Password: "wrongpassword",
	}
	badPwBody, _ := json.Marshal(badPwPayload)
	badPwReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(badPwBody))
	badPwReq.Header.Set("Content-Type", "application/json")
	badPwRec := httptest.NewRecorder()
	router.ServeHTTP(badPwRec, badPwReq)

	if badPwRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized on wrong password, got %d", badPwRec.Code)
	}

	// 6. GET /api/auth/me (Protected)
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+loginRes.Token)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)

	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/auth/me, got %d", meRec.Code)
	}
	var meRes models.UserResponse
	if err := json.NewDecoder(meRec.Body).Decode(&meRes); err != nil {
		t.Fatalf("failed to decode me response: %v", err)
	}
	if meRes.Email != "alan@sust.edu" {
		t.Fatalf("expected email alan@sust.edu, got %s", meRes.Email)
	}

	// 7. GET /api/auth/me with invalid token
	badTokenReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	badTokenReq.Header.Set("Authorization", "Bearer invalid-token-string")
	badTokenRec := httptest.NewRecorder()
	router.ServeHTTP(badTokenRec, badTokenReq)

	if badTokenRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized on invalid token, got %d", badTokenRec.Code)
	}
}

func TestQuizCRUDAndIsolation(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	// Helper to register an instructor and obtain their token
	registerInstructor := func(name, email, password string) string {
		payload := models.RegisterRequest{Name: name, Email: email, Password: password, Role: models.RoleInstructor}
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var res models.AuthResponse
		_ = json.NewDecoder(w.Body).Decode(&res)
		return res.Token
	}

	tokenA := registerInstructor("Instructor A", "inst_a@sust.edu", "password123")
	tokenB := registerInstructor("Instructor B", "inst_b@sust.edu", "password123")

	// 1. Unauthorized Access Rejection on /api/quizzes
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/quizzes", nil)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for unauthenticated GET /api/quizzes, got %d", unauthRec.Code)
	}

	// 2. Create Quiz Validation Errors
	invalidQuizCases := []struct {
		name     string
		payload  models.CreateQuizRequest
		expected int
	}{
		{"empty title", models.CreateQuizRequest{Title: "", Questions: []models.CreateQuestionRequest{
			{QuestionText: "Q?", Options: []models.CreateOptionRequest{{OptionText: "A", IsCorrect: true}, {OptionText: "B", IsCorrect: false}}},
		}}, http.StatusBadRequest},
		{"no questions", models.CreateQuizRequest{Title: "Title", Questions: []models.CreateQuestionRequest{}}, http.StatusBadRequest},
		{"question with 1 option", models.CreateQuizRequest{Title: "Title", Questions: []models.CreateQuestionRequest{
			{QuestionText: "Q?", Options: []models.CreateOptionRequest{{OptionText: "A", IsCorrect: true}}},
		}}, http.StatusBadRequest},
	}
	for _, tc := range invalidQuizCases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := json.Marshal(tc.payload)
			r := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(b))
			r.Header.Set("Authorization", "Bearer "+tokenA)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != tc.expected {
				t.Fatalf("expected %d, got %d. Body: %s", tc.expected, w.Code, w.Body.String())
			}
		})
	}

	// 3. Successful Multi-Question Quiz Creation
	createPayload := models.CreateQuizRequest{
		Title:       "Operating Systems & Concurrency",
		Description: "Week 4 Live Quiz",
		Questions: []models.CreateQuestionRequest{
			{
				QuestionText: "Which Go primitive is best for fan-in state serialization?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 20,
				Points:       1000,
				Options: []models.CreateOptionRequest{
					{OptionText: "Channels", IsCorrect: true},
					{OptionText: "init() functions", IsCorrect: false},
					{OptionText: "defer statements", IsCorrect: false},
					{OptionText: "panic/recover", IsCorrect: false},
				},
			},
			{
				QuestionText: "What does SQLite WAL mode stand for?",
				QuestionType: "MULTIPLE_CHOICE",
				TimeLimitSec: 0, // Should default to 30
				Points:       0, // Should default to 1000
				Options: []models.CreateOptionRequest{
					{OptionText: "Write-Ahead Logging", IsCorrect: true},
					{OptionText: "Wide Access Layer", IsCorrect: false},
				},
			},
		},
	}

	createBody, _ := json.Marshal(createPayload)
	createReq := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(createBody))
	createReq.Header.Set("Authorization", "Bearer "+tokenA)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on POST /api/quizzes, got %d. Body: %s", createRec.Code, createRec.Body.String())
	}

	var createdQuiz models.Quiz
	if err := json.NewDecoder(createRec.Body).Decode(&createdQuiz); err != nil {
		t.Fatalf("failed to decode created quiz: %v", err)
	}

	if createdQuiz.ID == "" {
		t.Fatalf("expected non-empty quiz id")
	}
	if len(createdQuiz.Questions) != 2 {
		t.Fatalf("expected 2 questions, got %d", len(createdQuiz.Questions))
	}
	if createdQuiz.Questions[0].Options[0].OptionText != "Channels" {
		t.Fatalf("expected first option to be 'Channels', got %s", createdQuiz.Questions[0].Options[0].OptionText)
	}
	if createdQuiz.Questions[1].TimeLimitSec != 30 {
		t.Fatalf("expected default time_limit_sec 30, got %d", createdQuiz.Questions[1].TimeLimitSec)
	}
	if createdQuiz.Questions[1].Points != 1000 {
		t.Fatalf("expected default points 1000, got %d", createdQuiz.Questions[1].Points)
	}

	// 4. List Quizzes for Instructor A
	listReq := httptest.NewRequest(http.MethodGet, "/api/quizzes", nil)
	listReq.Header.Set("Authorization", "Bearer "+tokenA)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from GET /api/quizzes, got %d", listRec.Code)
	}

	var quizzesA []models.Quiz
	if err := json.NewDecoder(listRec.Body).Decode(&quizzesA); err != nil {
		t.Fatalf("failed to decode quizzes list: %v", err)
	}
	if len(quizzesA) != 1 {
		t.Fatalf("expected 1 quiz for instructor A, got %d", len(quizzesA))
	}
	if quizzesA[0].QuestionCount != 2 {
		t.Fatalf("expected question_count 2, got %d", quizzesA[0].QuestionCount)
	}

	// List Quizzes for Instructor B (should be empty)
	listReqB := httptest.NewRequest(http.MethodGet, "/api/quizzes", nil)
	listReqB.Header.Set("Authorization", "Bearer "+tokenB)
	listRecB := httptest.NewRecorder()
	router.ServeHTTP(listRecB, listReqB)
	var quizzesB []models.Quiz
	_ = json.NewDecoder(listRecB.Body).Decode(&quizzesB)
	if len(quizzesB) != 0 {
		t.Fatalf("expected 0 quizzes for instructor B, got %d", len(quizzesB))
	}

	// 5. Get Quiz by ID for Owner (Instructor A)
	getReq := httptest.NewRequest(http.MethodGet, "/api/quizzes/"+createdQuiz.ID, nil)
	getReq.Header.Set("Authorization", "Bearer "+tokenA)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from GET /api/quizzes/{id}, got %d. Body: %s", getRec.Code, getRec.Body.String())
	}

	var fetchedQuiz models.Quiz
	if err := json.NewDecoder(getRec.Body).Decode(&fetchedQuiz); err != nil {
		t.Fatalf("failed to decode fetched quiz: %v", err)
	}
	if len(fetchedQuiz.Questions) != 2 || len(fetchedQuiz.Questions[0].Options) != 4 {
		t.Fatalf("expected nested questions (2) and options (4), got %d and %d",
			len(fetchedQuiz.Questions), len(fetchedQuiz.Questions[0].Options))
	}

	// 6. Cross-Instructor Access Prevention (Instructor B accessing Instructor A's quiz)
	crossGetReq := httptest.NewRequest(http.MethodGet, "/api/quizzes/"+createdQuiz.ID, nil)
	crossGetReq.Header.Set("Authorization", "Bearer "+tokenB)
	crossGetRec := httptest.NewRecorder()
	router.ServeHTTP(crossGetRec, crossGetReq)

	if crossGetRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-instructor access, got %d", crossGetRec.Code)
	}

	// Cross-Instructor Delete Prevention
	crossDelReq := httptest.NewRequest(http.MethodDelete, "/api/quizzes/"+createdQuiz.ID, nil)
	crossDelReq.Header.Set("Authorization", "Bearer "+tokenB)
	crossDelRec := httptest.NewRecorder()
	router.ServeHTTP(crossDelRec, crossDelReq)

	if crossDelRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on cross-instructor delete, got %d", crossDelRec.Code)
	}

	// 7. Successful Deletion by Owner (Instructor A)
	delReq := httptest.NewRequest(http.MethodDelete, "/api/quizzes/"+createdQuiz.ID, nil)
	delReq.Header.Set("Authorization", "Bearer "+tokenA)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)

	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on delete, got %d. Body: %s", delRec.Code, delRec.Body.String())
	}

	// Subsequent GET returns 404
	afterDelGet := httptest.NewRequest(http.MethodGet, "/api/quizzes/"+createdQuiz.ID, nil)
	afterDelGet.Header.Set("Authorization", "Bearer "+tokenA)
	afterDelRec := httptest.NewRecorder()
	router.ServeHTTP(afterDelRec, afterDelGet)

	if afterDelRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found after deletion, got %d", afterDelRec.Code)
	}

	// 8. Verify SQLite Database Cascade Deletion
	var questionCount, optionCount int
	_ = database.QueryRow("SELECT COUNT(*) FROM questions WHERE quiz_id = ?", createdQuiz.ID).Scan(&questionCount)
	if questionCount != 0 {
		t.Fatalf("expected 0 questions remaining after cascade delete, found %d", questionCount)
	}

	_ = database.QueryRow(`
		SELECT COUNT(*) FROM options o
		JOIN questions q ON o.question_id = q.id
		WHERE q.quiz_id = ?
	`, createdQuiz.ID).Scan(&optionCount)
	if optionCount != 0 {
		t.Fatalf("expected 0 options remaining after cascade delete, found %d", optionCount)
	}
}

func TestSessionLaunchAndStatus(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	registerInstructor := func(name, email, password string) string {
		payload := models.RegisterRequest{Name: name, Email: email, Password: password, Role: models.RoleInstructor}
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var res models.AuthResponse
		_ = json.NewDecoder(w.Body).Decode(&res)
		return res.Token
	}

	tokenA := registerInstructor("Instructor A", "sess_a@sust.edu", "password123")
	tokenB := registerInstructor("Instructor B", "sess_b@sust.edu", "password123")

	// Create quiz owned by A
	createQuizPayload := models.CreateQuizRequest{
		Title: "Distributed Systems Quiz",
		Questions: []models.CreateQuestionRequest{
			{
				QuestionText: "What is Raft?",
				TimeLimitSec: 15,
				Options: []models.CreateOptionRequest{
					{OptionText: "Consensus algorithm", IsCorrect: true},
					{OptionText: "Sorting algorithm", IsCorrect: false},
				},
			},
		},
	}
	qb, _ := json.Marshal(createQuizPayload)
	qReq := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(qb))
	qReq.Header.Set("Authorization", "Bearer "+tokenA)
	qReq.Header.Set("Content-Type", "application/json")
	qRec := httptest.NewRecorder()
	router.ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating quiz, got %d", qRec.Code)
	}
	var quiz models.Quiz
	_ = json.NewDecoder(qRec.Body).Decode(&quiz)

	// 1. Unauthenticated launch rejected
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quiz.ID+`"}`)))
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated POST /api/sessions, got %d", unauthRec.Code)
	}

	// 2. Non-owner launch rejected (403)
	crossReq := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quiz.ID+`"}`)))
	crossReq.Header.Set("Authorization", "Bearer "+tokenB)
	crossReq.Header.Set("Content-Type", "application/json")
	crossRec := httptest.NewRecorder()
	router.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner launching session, got %d", crossRec.Code)
	}

	// 3. Valid launch by owner (201)
	launchReq := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quiz.ID+`"}`)))
	launchReq.Header.Set("Authorization", "Bearer "+tokenA)
	launchReq.Header.Set("Content-Type", "application/json")
	launchRec := httptest.NewRecorder()
	router.ServeHTTP(launchRec, launchReq)
	if launchRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 launching session, got %d: %s", launchRec.Code, launchRec.Body.String())
	}

	var sessRes models.CreateSessionResponse
	if err := json.NewDecoder(launchRec.Body).Decode(&sessRes); err != nil {
		t.Fatalf("decode session response: %v", err)
	}
	if len(sessRes.PIN) != 6 {
		t.Fatalf("expected 6-digit PIN, got %q", sessRes.PIN)
	}
	if sessRes.Status != ws.StatusLobby {
		t.Fatalf("expected status LOBBY, got %q", sessRes.Status)
	}
	if sessRes.JoinURL != "http://quiz.local:8080/join?pin="+sessRes.PIN {
		t.Fatalf("unexpected join_url %q", sessRes.JoinURL)
	}

	// Verify DB row exists
	var dbPIN string
	if err := database.QueryRow("SELECT pin FROM sessions WHERE id = ?", sessRes.SessionID).Scan(&dbPIN); err != nil || dbPIN != sessRes.PIN {
		t.Fatalf("expected session persisted in SQLite with PIN %s, err=%v dbPIN=%s", sessRes.PIN, err, dbPIN)
	}

	// 4. Public GET /api/sessions/{pin}
	statusReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sessRes.PIN, nil)
	statusRec := httptest.NewRecorder()
	router.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/sessions/{pin}, got %d", statusRec.Code)
	}
	var summary ws.RoomStatusSummary
	_ = json.NewDecoder(statusRec.Body).Decode(&summary)
	if summary.PIN != sessRes.PIN || summary.Status != ws.StatusLobby || summary.ParticipantCount != 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	// 5. Unknown PIN returns 404
	notFoundReq := httptest.NewRequest(http.MethodGet, "/api/sessions/000000", nil)
	notFoundRec := httptest.NewRecorder()
	router.ServeHTTP(notFoundRec, notFoundReq)
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown PIN, got %d", notFoundRec.Code)
	}
}

func TestListSessionsAndInstructorIsolation(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	registerInstructor := func(name, email, password string) string {
		payload := models.RegisterRequest{Name: name, Email: email, Password: password, Role: models.RoleInstructor}
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var res models.AuthResponse
		_ = json.NewDecoder(w.Body).Decode(&res)
		return res.Token
	}

	createQuiz := func(token, title string) string {
		payload := models.CreateQuizRequest{
			Title: title,
			Questions: []models.CreateQuestionRequest{
				{
					QuestionText: "Sample Q?",
					TimeLimitSec: 20,
					Options: []models.CreateOptionRequest{
						{OptionText: "Yes", IsCorrect: true},
						{OptionText: "No", IsCorrect: false},
					},
				},
			},
		}
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var q models.Quiz
		_ = json.NewDecoder(w.Body).Decode(&q)
		return q.ID
	}

	launchSession := func(token, quizID string) models.CreateSessionResponse {
		r := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quizID+`"}`)))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201 launching session, got %d: %s", w.Code, w.Body.String())
		}
		var res models.CreateSessionResponse
		_ = json.NewDecoder(w.Body).Decode(&res)
		return res
	}

	tokenA := registerInstructor("Prof. A", "list_a@sust.edu", "password123")
	tokenB := registerInstructor("Prof. B", "list_b@sust.edu", "password123")

	// 1. Unauthenticated GET /api/sessions rejected
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated GET /api/sessions, got %d", unauthRec.Code)
	}

	// 2. Launch 2 sessions for A and 1 for B
	quizA1 := createQuiz(tokenA, "Quiz Alpha")
	quizA2 := createQuiz(tokenA, "Quiz Beta")
	quizB1 := createQuiz(tokenB, "Quiz Gamma")

	sessA1 := launchSession(tokenA, quizA1)
	time.Sleep(15 * time.Millisecond)
	sessA2 := launchSession(tokenA, quizA2)
	sessB1 := launchSession(tokenB, quizB1)

	// 3. Instructor A sees only their 2 sessions, newest first
	listReqA := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	listReqA.Header.Set("Authorization", "Bearer "+tokenA)
	listRecA := httptest.NewRecorder()
	router.ServeHTTP(listRecA, listReqA)
	if listRecA.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/sessions, got %d", listRecA.Code)
	}

	var itemsA []models.SessionListItem
	if err := json.NewDecoder(listRecA.Body).Decode(&itemsA); err != nil {
		t.Fatalf("decode sessions A: %v", err)
	}
	if len(itemsA) != 2 {
		t.Fatalf("expected 2 sessions for instructor A, got %d", len(itemsA))
	}
	if itemsA[0].ID != sessA2.SessionID || itemsA[0].QuizTitle != "Quiz Beta" {
		t.Fatalf("expected newest session first (%s / Quiz Beta), got %+v", sessA2.SessionID, itemsA[0])
	}
	if itemsA[1].ID != sessA1.SessionID || itemsA[1].QuizTitle != "Quiz Alpha" {
		t.Fatalf("expected older session second (%s / Quiz Alpha), got %+v", sessA1.SessionID, itemsA[1])
	}

	// 4. Instructor B sees only their 1 session
	listReqB := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	listReqB.Header.Set("Authorization", "Bearer "+tokenB)
	listRecB := httptest.NewRecorder()
	router.ServeHTTP(listRecB, listReqB)
	var itemsB []models.SessionListItem
	_ = json.NewDecoder(listRecB.Body).Decode(&itemsB)
	if len(itemsB) != 1 || itemsB[0].ID != sessB1.SessionID || itemsB[0].QuizTitle != "Quiz Gamma" {
		t.Fatalf("expected only instructor B's session (%s), got %+v", sessB1.SessionID, itemsB)
	}
}

func TestStaticFrontendAssets(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	routes := []string{
		"/",
		"/student",
		"/join?pin=123456",
		"/css/app.css",
		"/js/api.js",
		"/js/dashboard.js",
		"/js/quiz-builder.js",
		"/js/host.js",
		"/js/student.js",
		"/vendor/chart.umd.min.js",
		"/vendor/qrcode.min.js",
	}

	for _, path := range routes {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 OK for %s, got %d", path, rec.Code)
			}
			if rec.Body.Len() == 0 {
				t.Fatalf("expected non-empty body for %s", path)
			}
		})
	}
}

func TestReportEndpointsCSVPDFAndIsolation(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	registerInstructor := func(name, email, password string) string {
		payload := models.RegisterRequest{Name: name, Email: email, Password: password, Role: models.RoleInstructor}
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var res models.AuthResponse
		_ = json.NewDecoder(w.Body).Decode(&res)
		return res.Token
	}

	tokenA := registerInstructor("Prof. A", "rep_a@sust.edu", "password123")
	tokenB := registerInstructor("Prof. B", "rep_b@sust.edu", "password123")

	// Create quiz for A
	qb, _ := json.Marshal(models.CreateQuizRequest{
		Title: "Report Export Quiz",
		Questions: []models.CreateQuestionRequest{
			{
				QuestionText: "2 + 2 = ?",
				TimeLimitSec: 20,
				Points:       1000,
				Options: []models.CreateOptionRequest{
					{OptionText: "4", IsCorrect: true},
					{OptionText: "5", IsCorrect: false},
				},
			},
		},
	})
	qReq := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(qb))
	qReq.Header.Set("Authorization", "Bearer "+tokenA)
	qReq.Header.Set("Content-Type", "application/json")
	qRec := httptest.NewRecorder()
	router.ServeHTTP(qRec, qReq)
	var quiz models.Quiz
	_ = json.NewDecoder(qRec.Body).Decode(&quiz)

	// Launch session for A
	sReq := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quiz.ID+`"}`)))
	sReq.Header.Set("Authorization", "Bearer "+tokenA)
	sReq.Header.Set("Content-Type", "application/json")
	sRec := httptest.NewRecorder()
	router.ServeHTTP(sRec, sReq)
	var sess models.CreateSessionResponse
	_ = json.NewDecoder(sRec.Body).Decode(&sess)

	activeReveal := httptest.NewRequest(http.MethodPost, "/api/sessions/"+sess.SessionID+"/reveal", nil)
	activeReveal.Header.Set("Authorization", "Bearer "+tokenA)
	activeRevealRec := httptest.NewRecorder()
	router.ServeHTTP(activeRevealRec, activeReveal)
	if activeRevealRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 revealing an active session, got %d: %s", activeRevealRec.Code, activeRevealRec.Body.String())
	}
	activeReview := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review", nil)
	activeReview.Header.Set("Authorization", "Bearer "+tokenA)
	activeReviewRec := httptest.NewRecorder()
	router.ServeHTTP(activeReviewRec, activeReview)
	if activeReviewRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 reviewing an active session, got %d", activeReviewRec.Code)
	}

	nonOwnerReveal := httptest.NewRequest(http.MethodPost, "/api/sessions/"+sess.SessionID+"/reveal", nil)
	nonOwnerReveal.Header.Set("Authorization", "Bearer "+tokenB)
	nonOwnerRevealRec := httptest.NewRecorder()
	router.ServeHTTP(nonOwnerRevealRec, nonOwnerReveal)
	if nonOwnerRevealRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 revealing another instructor's session, got %d", nonOwnerRevealRec.Code)
	}

	// Seed a response & Q&A directly into SQLite
	_, err := database.Exec(`
		INSERT INTO responses (id, session_id, question_id, student_id, student_nickname, selected_option_id, is_correct, response_time_ms, score_awarded)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, uuid.NewString(), sess.SessionID, quiz.Questions[0].ID, "stu-1", "Tanvir", quiz.Questions[0].Options[0].ID, true, 350, 991)
	if err != nil {
		t.Fatalf("seed response: %v", err)
	}

	// 1. Unauthenticated access rejected (401)
	for _, path := range []string{
		"/api/sessions/" + sess.SessionID + "/report/csv",
		"/api/sessions/" + sess.SessionID + "/report/pdf",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauthenticated %s, got %d", path, rec.Code)
		}
	}

	// 2. Non-owner instructor B rejected (403)
	for _, path := range []string{
		"/api/sessions/" + sess.SessionID + "/report/csv",
		"/api/sessions/" + sess.SessionID + "/report/pdf",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+tokenB)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for non-owner %s, got %d", path, rec.Code)
		}
	}

	// 3. Missing session returns 404
	notFoundReq := httptest.NewRequest(http.MethodGet, "/api/sessions/does-not-exist/report/csv", nil)
	notFoundReq.Header.Set("Authorization", "Bearer "+tokenA)
	notFoundRec := httptest.NewRecorder()
	router.ServeHTTP(notFoundRec, notFoundReq)
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing session report, got %d", notFoundRec.Code)
	}

	// 4. Owner A downloads valid CSV
	csvReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/report/csv", nil)
	csvReq.Header.Set("Authorization", "Bearer "+tokenA)
	csvRec := httptest.NewRecorder()
	router.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on CSV report, got %d: %s", csvRec.Code, csvRec.Body.String())
	}
	if disp := csvRec.Header().Get("Content-Disposition"); !strings.Contains(disp, "attachment;") || !strings.Contains(disp, ".csv") {
		t.Fatalf("unexpected CSV Content-Disposition: %q", disp)
	}
	csvRows, err := csv.NewReader(bytes.NewReader(csvRec.Body.Bytes())).ReadAll()
	if err != nil || len(csvRows) != 2 {
		t.Fatalf("expected 2 CSV rows, got %d err=%v", len(csvRows), err)
	}
	if csvRows[1][1] != "Tanvir" || csvRows[1][6] != "991" {
		t.Fatalf("unexpected CSV row: %v", csvRows[1])
	}

	// 5. Owner A downloads valid PDF
	pdfReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/report/pdf", nil)
	pdfReq.Header.Set("Authorization", "Bearer "+tokenA)
	pdfRec := httptest.NewRecorder()
	router.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PDF report, got %d: %s", pdfRec.Code, pdfRec.Body.String())
	}
	if disp := pdfRec.Header().Get("Content-Disposition"); !strings.Contains(disp, "attachment;") || !strings.Contains(disp, ".pdf") {
		t.Fatalf("unexpected PDF Content-Disposition: %q", disp)
	}
	if !bytes.HasPrefix(pdfRec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid %%PDF- header, got %q", pdfRec.Body.String()[:min(pdfRec.Body.Len(), 16)])
	}
}

func TestRoleBasedAuthIsolationAndStudentHistory(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.InitDB(filepath.Join(tempDir, "rbac_test.db"))
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer database.Close()

	userRepo := db.NewUserRepo(database)
	quizRepo := db.NewQuizRepo(database)
	sessionRepo := db.NewSessionRepo(database)
	tokenService := auth.NewTokenService("rbac-test-secret-key")
	reportService := reports.NewService(database)
	worker := persistence.NewAsyncWorker(database)
	hub := ws.NewHub(worker)

	router := api.NewRouter(api.RouterConfig{
		AuthHandler:    api.NewAuthHandler(userRepo, tokenService),
		QuizHandler:    api.NewQuizHandler(quizRepo),
		SessionHandler: api.NewSessionHandler(quizRepo, sessionRepo, hub, "http://quiz.local:8080"),
		ReportHandler:  api.NewReportHandler(reportService),
		WSHandler:      ws.NewHandler(hub, tokenService),
		TokenService:   tokenService,
	})
	srv := httptest.NewServer(router)
	defer srv.Close()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
		_ = worker.Shutdown(ctx)
	}()

	registerUser := func(name, email, password, role string) models.AuthResponse {
		b, _ := json.Marshal(models.RegisterRequest{
			Name: name, Email: email, Password: password, Role: role,
		})
		r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusCreated {
			t.Fatalf("register %s (%s) failed with %d: %s", email, role, w.Code, w.Body.String())
		}
		var res models.AuthResponse
		_ = json.NewDecoder(w.Body).Decode(&res)
		return res
	}

	instA := registerUser("Prof. A", "prof_a@sust.edu", "password123", models.RoleInstructor)
	instB := registerUser("Prof. B", "prof_b@sust.edu", "password123", models.RoleInstructor)
	stu1 := registerUser("Ayesha", "ayesha@student.sust.edu", "password123", models.RoleStudent)
	stu2 := registerUser("Rafiq", "rafiq@student.sust.edu", "password123", models.RoleStudent)

	if stu1.User.Role != models.RoleStudent || instA.User.Role != models.RoleInstructor {
		t.Fatalf("unexpected roles: stu1=%s instA=%s", stu1.User.Role, instA.User.Role)
	}

	// Student login also returns role == "student"
	loginBody, _ := json.Marshal(models.LoginRequest{Email: "ayesha@student.sust.edu", Password: "password123"})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on student login, got %d", loginRec.Code)
	}
	var stuLogin models.AuthResponse
	_ = json.NewDecoder(loginRec.Body).Decode(&stuLogin)
	if stuLogin.User.Role != models.RoleStudent {
		t.Fatalf("expected student role on login, got %s", stuLogin.User.Role)
	}

	// Instructor A creates a quiz and launches a live session
	qb, _ := json.Marshal(models.CreateQuizRequest{
		Title: "RBAC & History Quiz",
		Questions: []models.CreateQuestionRequest{
			{
				QuestionText: "What HTTP status indicates forbidden?",
				TimeLimitSec: 20,
				Points:       1000,
				Options: []models.CreateOptionRequest{
					{OptionText: "403", IsCorrect: true},
					{OptionText: "200", IsCorrect: false},
				},
			},
		},
	})
	qReq := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(qb))
	qReq.Header.Set("Authorization", "Bearer "+instA.Token)
	qReq.Header.Set("Content-Type", "application/json")
	qRec := httptest.NewRecorder()
	router.ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating quiz, got %d", qRec.Code)
	}
	var quiz models.Quiz
	_ = json.NewDecoder(qRec.Body).Decode(&quiz)

	sReq := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quiz.ID+`"}`)))
	sReq.Header.Set("Authorization", "Bearer "+instA.Token)
	sReq.Header.Set("Content-Type", "application/json")
	sRec := httptest.NewRecorder()
	router.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 launching session, got %d", sRec.Code)
	}
	var sess models.CreateSessionResponse
	_ = json.NewDecoder(sRec.Body).Decode(&sess)

	// Student token MUST receive 403 Forbidden on ALL instructor-only REST endpoints
	instructorEndpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/quizzes", `{"title":"Hack","questions":[{"question_text":"Q","options":[{"option_text":"A","is_correct":true},{"option_text":"B","is_correct":false}]}]}`},
		{http.MethodGet, "/api/quizzes", ""},
		{http.MethodGet, "/api/quizzes/" + quiz.ID, ""},
		{http.MethodDelete, "/api/quizzes/" + quiz.ID, ""},
		{http.MethodPost, "/api/sessions", `{"quiz_id":"` + quiz.ID + `"}`},
		{http.MethodPost, "/api/sessions/" + sess.SessionID + "/reveal", `{"revealed":true}`},
		{http.MethodGet, "/api/sessions", ""},
		{http.MethodGet, "/api/sessions/" + sess.SessionID + "/report/csv", ""},
		{http.MethodGet, "/api/sessions/" + sess.SessionID + "/report/pdf", ""},
	}
	for _, ep := range instructorEndpoints {
		req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		req.Header.Set("Authorization", "Bearer "+stu1.Token)
		if ep.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for student on %s %s, got %d (%s)", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}

	// Instructor B cannot view or launch Instructor A's quiz
	getB := httptest.NewRequest(http.MethodGet, "/api/quizzes/"+quiz.ID, nil)
	getB.Header.Set("Authorization", "Bearer "+instB.Token)
	recB := httptest.NewRecorder()
	router.ServeHTTP(recB, getB)
	if recB.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Instructor B viewing A's quiz, got %d", recB.Code)
	}

	launchB := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewReader([]byte(`{"quiz_id":"`+quiz.ID+`"}`)))
	launchB.Header.Set("Authorization", "Bearer "+instB.Token)
	launchB.Header.Set("Content-Type", "application/json")
	recLaunchB := httptest.NewRecorder()
	router.ServeHTTP(recLaunchB, launchB)
	if recLaunchB.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Instructor B launching A's quiz, got %d", recLaunchB.Code)
	}

	// Student cannot connect to host WebSocket endpoint
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")
	_, wsResp, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+sess.PIN+"?role=host&token="+stu1.Token, nil)
	if err == nil || wsResp == nil || wsResp.StatusCode != http.StatusForbidden {
		status := 0
		if wsResp != nil {
			status = wsResp.StatusCode
		}
		t.Fatalf("expected 403 on student connecting as host WS, got err=%v status=%d", err, status)
	}

	// Connect Host A, Logged-in Student 1, and Guest Student over WebSocket
	hostConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+sess.PIN+"?role=host&token="+instA.Token, nil)
	if err != nil {
		t.Fatalf("host ws dial: %v", err)
	}
	defer hostConn.Close()

	stu1Conn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+sess.PIN+"?role=student&nickname=Ayesha&client_id=stu1-cid&token="+stu1.Token, nil)
	if err != nil {
		t.Fatalf("logged-in student ws dial: %v", err)
	}
	defer stu1Conn.Close()

	guestConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/sessions/"+sess.PIN+"?role=student&nickname=GuestUser&client_id=guest-cid", nil)
	if err != nil {
		t.Fatalf("guest student ws dial: %v", err)
	}
	defer guestConn.Close()

	readUntilType := func(c *websocket.Conn, target string) ws.Envelope {
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				t.Fatalf("ws read waiting for %s: %v", target, err)
			}
			var env ws.Envelope
			if err := json.Unmarshal(data, &env); err == nil && env.Type == target {
				return env
			}
		}
	}

	readUntilType(hostConn, ws.MsgRoomState)
	readUntilType(stu1Conn, ws.MsgRoomState)
	readUntilType(guestConn, ws.MsgRoomState)

	// Host starts question, both students answer correctly
	if err := hostConn.WriteJSON(ws.Envelope{Type: ws.MsgStartQuestion}); err != nil {
		t.Fatalf("host start question: %v", err)
	}
	readUntilType(stu1Conn, ws.MsgQuestionStarted)
	readUntilType(guestConn, ws.MsgQuestionStarted)

	ansPayload, _ := json.Marshal(ws.SubmitAnswerPayload{
		QuestionID: quiz.Questions[0].ID,
		OptionID:   quiz.Questions[0].Options[0].ID,
	})
	_ = stu1Conn.WriteJSON(ws.Envelope{Type: ws.MsgSubmitAnswer, Payload: ansPayload})
	_ = guestConn.WriteJSON(ws.Envelope{Type: ws.MsgSubmitAnswer, Payload: ansPayload})
	readUntilType(stu1Conn, ws.MsgAnswerAck)
	readUntilType(guestConn, ws.MsgAnswerAck)

	// Host ends session so AsyncWorker flushes immediately
	_ = hostConn.WriteJSON(ws.Envelope{Type: ws.MsgEndSession})
	readUntilType(stu1Conn, ws.MsgSessionEnd)

	// An immediate review request flushes queued answer and session-end events first.
	instructorReviewReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review", nil)
	instructorReviewReq.Header.Set("Authorization", "Bearer "+instA.Token)
	instructorReviewRec := httptest.NewRecorder()
	router.ServeHTTP(instructorReviewRec, instructorReviewReq)
	if instructorReviewRec.Code != http.StatusOK {
		t.Fatalf("expected owner review before reveal, got %d: %s", instructorReviewRec.Code, instructorReviewRec.Body.String())
	}
	var instructorReview models.SessionReview
	if err := json.NewDecoder(instructorReviewRec.Body).Decode(&instructorReview); err != nil {
		t.Fatalf("decode instructor review: %v", err)
	}
	if instructorReview.AnswersRevealed || len(instructorReview.Questions) != 1 || instructorReview.Questions[0].CorrectIndex != 0 || instructorReview.Questions[0].Options[0].Count != 2 {
		t.Fatalf("owner should see answer key while student reveal remains off: %+v", instructorReview)
	}

	studentLockedReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review", nil)
	studentLockedReq.Header.Set("Authorization", "Bearer "+stu1.Token)
	studentLockedRec := httptest.NewRecorder()
	router.ServeHTTP(studentLockedRec, studentLockedReq)
	if studentLockedRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unrevealed student review, got %d", studentLockedRec.Code)
	}
	var lockedError map[string]string
	_ = json.NewDecoder(studentLockedRec.Body).Decode(&lockedError)
	if lockedError["error"] != "Answers have not been revealed by the instructor yet." {
		t.Fatalf("unexpected locked review error: %v", lockedError)
	}

	guestLockedReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review?participant_id=guest-cid", nil)
	guestLockedRec := httptest.NewRecorder()
	router.ServeHTTP(guestLockedRec, guestLockedReq)
	if guestLockedRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unrevealed guest review, got %d", guestLockedRec.Code)
	}

	endedNonOwner := httptest.NewRequest(http.MethodPost, "/api/sessions/"+sess.SessionID+"/reveal", strings.NewReader(`{"revealed":true}`))
	endedNonOwner.Header.Set("Authorization", "Bearer "+instB.Token)
	endedNonOwnerRec := httptest.NewRecorder()
	router.ServeHTTP(endedNonOwnerRec, endedNonOwner)
	if endedNonOwnerRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner reveal after end, got %d", endedNonOwnerRec.Code)
	}

	revealReq := httptest.NewRequest(http.MethodPost, "/api/sessions/"+sess.SessionID+"/reveal", nil)
	revealReq.Header.Set("Authorization", "Bearer "+instA.Token)
	revealReq.Header.Set("Content-Type", "application/json")
	revealRec := httptest.NewRecorder()
	router.ServeHTTP(revealRec, revealReq)
	if revealRec.Code != http.StatusOK {
		t.Fatalf("expected owner reveal to return 200, got %d: %s", revealRec.Code, revealRec.Body.String())
	}
	var revealResult map[string]any
	_ = json.NewDecoder(revealRec.Body).Decode(&revealResult)
	if revealResult["answers_revealed"] != true {
		t.Fatalf("expected reveal response answers_revealed=true, got %v", revealResult)
	}
	var revealEvent ws.AnswersRevealedPayload
	if err := json.Unmarshal(readUntilType(hostConn, ws.MsgAnswersRevealed).Payload, &revealEvent); err != nil || !revealEvent.AnswersRevealed || revealEvent.SessionID != sess.SessionID {
		t.Fatalf("expected live ANSWERS_REVEALED broadcast, got %+v err=%v", revealEvent, err)
	}

	studentReviewReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review", nil)
	studentReviewReq.Header.Set("Authorization", "Bearer "+stu1.Token)
	studentReviewRec := httptest.NewRecorder()
	router.ServeHTTP(studentReviewRec, studentReviewReq)
	if studentReviewRec.Code != http.StatusOK {
		t.Fatalf("expected student review after reveal, got %d: %s", studentReviewRec.Code, studentReviewRec.Body.String())
	}
	var studentReview models.SessionReview
	if err := json.NewDecoder(studentReviewRec.Body).Decode(&studentReview); err != nil {
		t.Fatalf("decode student review: %v", err)
	}
	if len(studentReview.Questions) != 1 || studentReview.Questions[0].CorrectIndex != 0 || studentReview.Questions[0].SelectedOption == nil || *studentReview.Questions[0].SelectedOption != 0 || !studentReview.Questions[0].IsCorrect {
		t.Fatalf("expected student-specific answer and correctness, got %+v", studentReview)
	}

	guestReviewReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review?participant_id=guest-cid", nil)
	guestReviewRec := httptest.NewRecorder()
	router.ServeHTTP(guestReviewRec, guestReviewReq)
	if guestReviewRec.Code != http.StatusOK {
		t.Fatalf("expected guest review after reveal, got %d: %s", guestReviewRec.Code, guestReviewRec.Body.String())
	}
	guestNicknameReq := httptest.NewRequest(http.MethodGet, "/api/sessions/"+sess.SessionID+"/review?nickname=GuestUser", nil)
	guestNicknameRec := httptest.NewRecorder()
	router.ServeHTTP(guestNicknameRec, guestNicknameReq)
	if guestNicknameRec.Code != http.StatusOK {
		t.Fatalf("expected nickname-matched guest review after reveal, got %d: %s", guestNicknameRec.Code, guestNicknameRec.Body.String())
	}

	// Verify guest participant has NULL user_id in participants table
	var guestUID sql.NullString
	if err := database.QueryRow("SELECT user_id FROM participants WHERE session_id = ? AND client_id = ?", sess.SessionID, "guest-cid").Scan(&guestUID); err != nil {
		t.Fatalf("query guest participant: %v", err)
	}
	if guestUID.Valid {
		t.Fatalf("expected NULL user_id for guest participant, got %q", guestUID.String)
	}

	// Unauthenticated GET /api/student/history returns 401
	unauthHist := httptest.NewRequest(http.MethodGet, "/api/student/history", nil)
	unauthHistRec := httptest.NewRecorder()
	router.ServeHTTP(unauthHistRec, unauthHist)
	if unauthHistRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated student history, got %d", unauthHistRec.Code)
	}

	// Logged-in Student 1 sees their session & score in GET /api/student/history
	histReq1 := httptest.NewRequest(http.MethodGet, "/api/student/history", nil)
	histReq1.Header.Set("Authorization", "Bearer "+stu1.Token)
	histRec1 := httptest.NewRecorder()
	router.ServeHTTP(histRec1, histReq1)
	if histRec1.Code != http.StatusOK {
		t.Fatalf("expected 200 on student history, got %d", histRec1.Code)
	}
	var hist1 []models.StudentSessionHistoryItem
	_ = json.NewDecoder(histRec1.Body).Decode(&hist1)
	if len(hist1) != 1 {
		t.Fatalf("expected 1 session in student 1 history, got %d", len(hist1))
	}
	if hist1[0].SessionID != sess.SessionID || hist1[0].PIN != sess.PIN || hist1[0].Score < 500 || hist1[0].Status != ws.StatusCompleted || !hist1[0].AnswersRevealed {
		t.Fatalf("unexpected student 1 history item: %+v", hist1[0])
	}

	// Student 2 sees empty history (strictly scoped to user_id)
	histReq2 := httptest.NewRequest(http.MethodGet, "/api/student/history", nil)
	histReq2.Header.Set("Authorization", "Bearer "+stu2.Token)
	histRec2 := httptest.NewRecorder()
	router.ServeHTTP(histRec2, histReq2)
	var hist2 []models.StudentSessionHistoryItem
	_ = json.NewDecoder(histRec2.Body).Decode(&hist2)
	if len(hist2) != 0 {
		t.Fatalf("expected 0 sessions in student 2 history, got %d", len(hist2))
	}
}

func TestQuizEditLaunchProtectionAndDuplicate(t *testing.T) {
	router, database := setupTestApp(t)
	defer database.Close()

	register := func(name, email, role string) models.AuthResponse {
		body, _ := json.Marshal(models.RegisterRequest{Name: name, Email: email, Password: "password123", Role: role})
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("register %s: status=%d body=%s", email, rec.Code, rec.Body.String())
		}
		var response models.AuthResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode register response: %v", err)
		}
		return response
	}
	instructor := register("Instructor Edit", "edit-instructor@example.edu", models.RoleInstructor)
	otherInstructor := register("Other Instructor", "other-instructor@example.edu", models.RoleInstructor)
	student := register("Student Edit", "edit-student@example.edu", models.RoleStudent)

	initialPayload := models.CreateQuizRequest{
		Title:       "Original Quiz",
		Description: "Initial description",
		Questions: []models.CreateQuestionRequest{
			{QuestionText: "Remove me", TimeLimitSec: 20, Points: 500, Options: []models.CreateOptionRequest{{OptionText: "Yes", IsCorrect: true}, {OptionText: "No"}}},
			{QuestionText: "Keep and reorder", TimeLimitSec: 25, Points: 700, Options: []models.CreateOptionRequest{{OptionText: "A", IsCorrect: false}, {OptionText: "B", IsCorrect: true}}},
			{QuestionText: "Move to first", TimeLimitSec: 30, Points: 900, Options: []models.CreateOptionRequest{{OptionText: "C", IsCorrect: true}, {OptionText: "D"}}},
		},
	}
	createBody, _ := json.Marshal(initialPayload)
	createReq := httptest.NewRequest(http.MethodPost, "/api/quizzes", bytes.NewReader(createBody))
	createReq.Header.Set("Authorization", "Bearer "+instructor.Token)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create quiz: status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created models.Quiz
	_ = json.NewDecoder(createRec.Body).Decode(&created)

	request := func(method, path, token string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	getPath := "/api/quizzes/" + created.ID
	fetched := request(http.MethodGet, getPath, instructor.Token, nil)
	if fetched.Code != http.StatusOK {
		t.Fatalf("owner GET quiz: status=%d body=%s", fetched.Code, fetched.Body.String())
	}
	var details models.Quiz
	_ = json.NewDecoder(fetched.Body).Decode(&details)
	if details.SessionCount != 0 || !details.CanEdit || len(details.Questions) != 3 {
		t.Fatalf("unexpected initial quiz metadata: %+v", details)
	}

	updatedPayload := models.CreateQuizRequest{
		Title:       "Edited Quiz",
		Description: "Updated description",
		Questions: []models.CreateQuestionRequest{
			{QuestionText: "Move to first", TimeLimitSec: 35, Points: 1200, Options: []models.CreateOptionRequest{{OptionText: "D", IsCorrect: false}, {OptionText: "C", IsCorrect: true}, {OptionText: "E", IsCorrect: false}}},
			{QuestionText: "Keep and reorder, edited", TimeLimitSec: 45, Points: 1500, Options: []models.CreateOptionRequest{{OptionText: "B", IsCorrect: true}, {OptionText: "A", IsCorrect: false}}},
		},
	}
	updateBody, _ := json.Marshal(updatedPayload)
	updatedRec := request(http.MethodPut, getPath, instructor.Token, updateBody)
	if updatedRec.Code != http.StatusOK {
		t.Fatalf("update quiz: status=%d body=%s", updatedRec.Code, updatedRec.Body.String())
	}
	var updated models.Quiz
	_ = json.NewDecoder(updatedRec.Body).Decode(&updated)
	if updated.Title != "Edited Quiz" || updated.Description != "Updated description" || len(updated.Questions) != 2 {
		t.Fatalf("unexpected updated quiz: %+v", updated)
	}
	if updated.Questions[0].QuestionText != "Move to first" || updated.Questions[0].OrderIndex != 0 || updated.Questions[0].TimeLimitSec != 35 || len(updated.Questions[0].Options) != 3 || !updated.Questions[0].Options[1].IsCorrect {
		t.Fatalf("question order/content/options were not updated: %+v", updated.Questions[0])
	}
	if updated.Questions[1].QuestionText != "Keep and reorder, edited" || updated.Questions[1].OrderIndex != 1 || updated.Questions[1].Points != 1500 {
		t.Fatalf("second updated question did not retain requested order/fields: %+v", updated.Questions[1])
	}

	invalid := models.CreateQuizRequest{Title: "Invalid", Questions: []models.CreateQuestionRequest{{QuestionText: "No correct", TimeLimitSec: 20, Points: 100, Options: []models.CreateOptionRequest{{OptionText: "A"}, {OptionText: "B"}}}}}
	invalidBody, _ := json.Marshal(invalid)
	if rec := request(http.MethodPut, getPath, instructor.Token, invalidBody); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid correct option, got %d: %s", rec.Code, rec.Body.String())
	}
	invalid.Questions[0].Options[0].IsCorrect = true
	invalid.Questions[0].TimeLimitSec = 0
	invalidBody, _ = json.Marshal(invalid)
	if rec := request(http.MethodPut, getPath, instructor.Token, invalidBody); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-positive time limit, got %d", rec.Code)
	}

	if rec := request(http.MethodPut, getPath, otherInstructor.Token, updateBody); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner update, got %d", rec.Code)
	}
	if rec := request(http.MethodPut, getPath, student.Token, updateBody); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for student update, got %d", rec.Code)
	}
	if rec := request(http.MethodPut, "/api/quizzes/missing-quiz", instructor.Token, updateBody); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing quiz update, got %d", rec.Code)
	}
	if rec := request(http.MethodGet, "/api/quizzes/missing-quiz", instructor.Token, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing quiz detail, got %d", rec.Code)
	}

	list := request(http.MethodGet, "/api/quizzes", instructor.Token, nil)
	var listed []models.Quiz
	_ = json.NewDecoder(list.Body).Decode(&listed)
	if list.Code != http.StatusOK || len(listed) != 1 || listed[0].SessionCount != 0 || !listed[0].CanEdit {
		t.Fatalf("expected unlaunched quiz list metadata, status=%d quizzes=%+v", list.Code, listed)
	}

	launchBody, _ := json.Marshal(models.CreateSessionRequest{QuizID: created.ID})
	launch := request(http.MethodPost, "/api/sessions", instructor.Token, launchBody)
	if launch.Code != http.StatusCreated {
		t.Fatalf("launch edited quiz: status=%d body=%s", launch.Code, launch.Body.String())
	}
	var launched models.CreateSessionResponse
	_ = json.NewDecoder(launch.Body).Decode(&launched)
	var persistedText string
	if err := database.QueryRow(`SELECT q.question_text FROM questions q WHERE q.quiz_id = ? ORDER BY q.order_index LIMIT 1`, created.ID).Scan(&persistedText); err != nil || persistedText != "Move to first" {
		t.Fatalf("session should use updated first question, text=%q err=%v", persistedText, err)
	}

	list = request(http.MethodGet, "/api/quizzes", instructor.Token, nil)
	_ = json.NewDecoder(list.Body).Decode(&listed)
	if len(listed) != 1 || listed[0].SessionCount != 1 || listed[0].CanEdit {
		t.Fatalf("expected launched quiz to be non-editable, got %+v", listed)
	}
	beforeLaunchUpdate := request(http.MethodGet, getPath, instructor.Token, nil)
	var before models.Quiz
	_ = json.NewDecoder(beforeLaunchUpdate.Body).Decode(&before)
	blocked := request(http.MethodPut, getPath, instructor.Token, updateBody)
	if blocked.Code != http.StatusConflict {
		t.Fatalf("expected 409 updating launched quiz, got %d: %s", blocked.Code, blocked.Body.String())
	}
	afterLaunchUpdate := request(http.MethodGet, getPath, instructor.Token, nil)
	var after models.Quiz
	_ = json.NewDecoder(afterLaunchUpdate.Body).Decode(&after)
	if after.Title != before.Title || after.Questions[0].QuestionText != before.Questions[0].QuestionText {
		t.Fatalf("blocked update modified historical quiz: before=%+v after=%+v", before, after)
	}
	if deleted := request(http.MethodDelete, getPath, instructor.Token, nil); deleted.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting launched quiz, got %d", deleted.Code)
	}

	duplicate := request(http.MethodPost, getPath+"/duplicate", instructor.Token, nil)
	if duplicate.Code != http.StatusCreated {
		t.Fatalf("duplicate launched quiz: status=%d body=%s", duplicate.Code, duplicate.Body.String())
	}
	var copied models.Quiz
	_ = json.NewDecoder(duplicate.Body).Decode(&copied)
	if copied.ID == created.ID || copied.Title != "Edited Quiz (Copy)" || copied.SessionCount != 0 || !copied.CanEdit || len(copied.Questions) != len(before.Questions) {
		t.Fatalf("unexpected duplicated quiz: %+v", copied)
	}
	for questionIndex := range before.Questions {
		originalQuestion := before.Questions[questionIndex]
		copiedQuestion := copied.Questions[questionIndex]
		if originalQuestion.ID == copiedQuestion.ID || originalQuestion.QuestionText != copiedQuestion.QuestionText || len(originalQuestion.Options) != len(copiedQuestion.Options) {
			t.Fatalf("duplicate question mismatch at %d: original=%+v copy=%+v", questionIndex, originalQuestion, copiedQuestion)
		}
		for optionIndex := range originalQuestion.Options {
			if originalQuestion.Options[optionIndex].ID == copiedQuestion.Options[optionIndex].ID || originalQuestion.Options[optionIndex].OptionText != copiedQuestion.Options[optionIndex].OptionText || originalQuestion.Options[optionIndex].IsCorrect != copiedQuestion.Options[optionIndex].IsCorrect {
				t.Fatalf("duplicate option mismatch at question %d option %d", questionIndex, optionIndex)
			}
		}
	}
	if rec := request(http.MethodPost, getPath+"/duplicate", otherInstructor.Token, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 duplicating another instructor's quiz, got %d", rec.Code)
	}
}
