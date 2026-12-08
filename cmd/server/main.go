package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/api"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/config"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/db"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/persistence"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/reports"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

func main() {
	cfg := config.LoadConfig()
	log.Printf("[INFO] Starting server on port %s...", cfg.Port)

	// Initialize SQLite with WAL mode & run migrations
	database, err := db.InitDB(cfg.DBPath)
	if err != nil {
		log.Fatalf("[FATAL] Failed to initialize database: %v", err)
	}
	log.Printf("[INFO] Database initialized at %s with WAL mode", cfg.DBPath)

	// Repositories & Services
	userRepo := db.NewUserRepo(database)
	quizRepo := db.NewQuizRepo(database)
	sessionRepo := db.NewSessionRepo(database)
	tokenService := auth.NewTokenService(cfg.JWTSecret)
	reportService := reports.NewService(database)

	// Async DB Persistence Worker & In-memory WebSocket Hub
	worker := persistence.NewAsyncWorker(database)
	hub := ws.NewHub(worker)

	// Handlers
	authHandler := api.NewAuthHandler(userRepo, tokenService)
	quizHandler := api.NewQuizHandler(quizRepo)
	sessionHandler := api.NewSessionHandler(quizRepo, sessionRepo, hub, cfg.PublicBaseURL)
	reportHandler := api.NewReportHandler(reportService)
	wsHandler := ws.NewHandler(hub, tokenService)

	// Router
	router := api.NewRouter(api.RouterConfig{
		AuthHandler:    authHandler,
		QuizHandler:    quizHandler,
		SessionHandler: sessionHandler,
		ReportHandler:  reportHandler,
		WSHandler:      wsHandler,
		TokenService:   tokenService,
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in background goroutine
	go func() {
		log.Printf("[INFO] HTTP server listening on http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[FATAL] HTTP server error: %v", err)
		}
	}()

	// Graceful shutdown on SIGINT / SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)
	sig := <-quit
	log.Printf("[INFO] Received signal '%s', initiating graceful shutdown...", sig)

	// Graceful shutdown order: httpServer.Shutdown -> hub.Shutdown -> worker.Shutdown -> WAL checkpoint -> db.Close
	httpCtx, httpCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer httpCancel()
	if err := srv.Shutdown(httpCtx); err != nil {
		log.Printf("[ERROR] Server shutdown error: %v", err)
	}

	hubCtx, hubCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer hubCancel()
	if err := hub.Shutdown(hubCtx); err != nil {
		log.Printf("[ERROR] WebSocket hub shutdown error: %v", err)
	}

	workerCtx, workerCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer workerCancel()
	if err := worker.Shutdown(workerCtx); err != nil {
		log.Printf("[ERROR] Async persistence worker shutdown error: %v", err)
	}

	if _, err := database.Exec("PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
		log.Printf("[WARN] SQLite WAL checkpoint failed: %v", err)
	}
	if err := database.Close(); err != nil {
		log.Printf("[ERROR] Database close error: %v", err)
	}

	log.Println("[INFO] Server exited cleanly.")
}
