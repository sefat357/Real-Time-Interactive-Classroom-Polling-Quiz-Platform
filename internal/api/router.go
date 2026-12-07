package api

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

// RouterConfig contains dependencies required to build the HTTP routes.
type RouterConfig struct {
	AuthHandler    *AuthHandler
	QuizHandler    *QuizHandler
	SessionHandler *SessionHandler
	ReportHandler  *ReportHandler
	WSHandler      *ws.Handler
	TokenService   *auth.TokenService
	WebDir         string
}

// NewRouter constructs the http.Handler for the application using Go 1.22+ ServeMux.
func NewRouter(cfg RouterConfig) http.Handler {
	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Public Auth endpoints
	mux.HandleFunc("POST /api/auth/register", cfg.AuthHandler.Register)
	mux.HandleFunc("POST /api/auth/login", cfg.AuthHandler.Login)

	// Protected Auth endpoints (any authenticated user)
	protectedMe := cfg.TokenService.Middleware(http.HandlerFunc(cfg.AuthHandler.Me))
	mux.Handle("GET /api/auth/me", protectedMe)

	instructorOnly := func(h http.HandlerFunc) http.Handler {
		return cfg.TokenService.Middleware(auth.RequireRole(models.RoleInstructor)(h))
	}

	// Instructor-only Quiz endpoints
	mux.Handle("POST /api/quizzes", instructorOnly(cfg.QuizHandler.CreateQuiz))
	mux.Handle("GET /api/quizzes", instructorOnly(cfg.QuizHandler.ListQuizzes))
	mux.Handle("GET /api/quizzes/{id}", instructorOnly(cfg.QuizHandler.GetQuiz))
	mux.Handle("PUT /api/quizzes/{id}", instructorOnly(cfg.QuizHandler.UpdateQuiz))
	mux.Handle("POST /api/quizzes/{id}/duplicate", instructorOnly(cfg.QuizHandler.DuplicateQuiz))
	mux.Handle("DELETE /api/quizzes/{id}", instructorOnly(cfg.QuizHandler.DeleteQuiz))

	// Session, Student History & WebSocket endpoints
	if cfg.SessionHandler != nil {
		mux.Handle("POST /api/sessions", instructorOnly(cfg.SessionHandler.CreateSession))
		mux.Handle("GET /api/sessions", instructorOnly(cfg.SessionHandler.ListSessions))
		mux.Handle("POST /api/sessions/{id}/reveal", instructorOnly(cfg.SessionHandler.SetSessionAnswersRevealed))
		mux.Handle("GET /api/sessions/{id}/review", cfg.TokenService.OptionalMiddleware(http.HandlerFunc(cfg.SessionHandler.GetSessionReview)))
		mux.HandleFunc("GET /api/sessions/{pin}", cfg.SessionHandler.GetSessionStatus)
		mux.Handle("GET /api/student/history", cfg.TokenService.Middleware(http.HandlerFunc(cfg.SessionHandler.GetStudentHistory)))
	}
	if cfg.ReportHandler != nil {
		mux.Handle("GET /api/sessions/{id}/report/csv", instructorOnly(cfg.ReportHandler.DownloadCSV))
		mux.Handle("GET /api/sessions/{id}/report/pdf", instructorOnly(cfg.ReportHandler.DownloadPDF))
	}
	if cfg.WSHandler != nil {
		mux.HandleFunc("GET /ws/sessions/{pin}", cfg.WSHandler.ServeWS)
	}

	// Static frontend assets
	webDir := resolveWebDir(cfg.WebDir)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
	})
	mux.HandleFunc("GET /student", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
	})
	mux.HandleFunc("GET /join", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(webDir, "join.html"))
	})
	mux.Handle("GET /css/", http.StripPrefix("/css/", http.FileServer(http.Dir(filepath.Join(webDir, "css")))))
	mux.Handle("GET /js/", http.StripPrefix("/js/", http.FileServer(http.Dir(filepath.Join(webDir, "js")))))
	mux.Handle("GET /vendor/", http.StripPrefix("/vendor/", http.FileServer(http.Dir(filepath.Join(webDir, "vendor")))))
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(webDir))))

	return corsMiddleware(mux)
}

func resolveWebDir(dir string) string {
	if dir != "" {
		return dir
	}
	if _, err := os.Stat("web"); err == nil {
		return "web"
	}
	if _, err := os.Stat(filepath.Join("..", "..", "web")); err == nil {
		return filepath.Join("..", "..", "web")
	}
	return "web"
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
