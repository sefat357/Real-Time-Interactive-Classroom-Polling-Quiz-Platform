package api

import (
	"net/http"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

// RouterConfig contains dependencies required to build the HTTP routes.
type RouterConfig struct {
	AuthHandler    *AuthHandler
	QuizHandler    *QuizHandler
	SessionHandler *SessionHandler
	WSHandler      *ws.Handler
	TokenService   *auth.TokenService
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

	// Protected Auth endpoints
	protectedMe := cfg.TokenService.Middleware(http.HandlerFunc(cfg.AuthHandler.Me))
	mux.Handle("GET /api/auth/me", protectedMe)

	// Protected Quiz endpoints
	createQuiz := cfg.TokenService.Middleware(http.HandlerFunc(cfg.QuizHandler.CreateQuiz))
	listQuizzes := cfg.TokenService.Middleware(http.HandlerFunc(cfg.QuizHandler.ListQuizzes))
	getQuiz := cfg.TokenService.Middleware(http.HandlerFunc(cfg.QuizHandler.GetQuiz))
	deleteQuiz := cfg.TokenService.Middleware(http.HandlerFunc(cfg.QuizHandler.DeleteQuiz))

	mux.Handle("POST /api/quizzes", createQuiz)
	mux.Handle("GET /api/quizzes", listQuizzes)
	mux.Handle("GET /api/quizzes/{id}", getQuiz)
	mux.Handle("DELETE /api/quizzes/{id}", deleteQuiz)

	// Session & WebSocket endpoints
	if cfg.SessionHandler != nil {
		createSession := cfg.TokenService.Middleware(http.HandlerFunc(cfg.SessionHandler.CreateSession))
		mux.Handle("POST /api/sessions", createSession)
		mux.HandleFunc("GET /api/sessions/{pin}", cfg.SessionHandler.GetSessionStatus)
	}
	if cfg.WSHandler != nil {
		mux.HandleFunc("GET /ws/sessions/{pin}", cfg.WSHandler.ServeWS)
	}

	return corsMiddleware(mux)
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
