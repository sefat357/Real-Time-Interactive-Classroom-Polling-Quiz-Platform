package ws

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/auth"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// Handler handles WebSocket upgrade requests for live quiz sessions.
type Handler struct {
	hub          *Hub
	tokenService *auth.TokenService
}

// NewHandler creates a WebSocket HTTP handler.
func NewHandler(hub *Hub, tokenService *auth.TokenService) *Handler {
	return &Handler{
		hub:          hub,
		tokenService: tokenService,
	}
}

// ServeWS upgrades HTTP requests to WebSocket connections at GET /ws/sessions/{pin}.
func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	pin := strings.TrimSpace(r.PathValue("pin"))
	if pin == "" {
		writeJSONError(w, http.StatusBadRequest, "session pin is required")
		return
	}

	room, ok := h.hub.GetRoom(pin)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "session room not found")
		return
	}

	role := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("role")))
	var clientID, nickname string
	var authUserID *string

	switch role {
	case RoleHost:
		token := strings.TrimSpace(r.URL.Query().Get("token"))
		if token == "" {
			authHeader := r.Header.Get("Authorization")
			if parts := strings.SplitN(authHeader, " ", 2); len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				token = strings.TrimSpace(parts[1])
			}
		}
		if token == "" {
			writeJSONError(w, http.StatusUnauthorized, "host authentication token required")
			return
		}

		claims, err := h.tokenService.ValidateToken(token)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}

		if claims.Role != "" && claims.Role != models.RoleInstructor {
			writeJSONError(w, http.StatusForbidden, "forbidden: instructor role required to host a session")
			return
		}

		if claims.UserID != room.InstructorID() {
			writeJSONError(w, http.StatusForbidden, "forbidden: only the room owner can connect as host")
			return
		}

		clientID = claims.UserID
		nickname = claims.Name

	case RoleStudent:
		nickname = strings.TrimSpace(r.URL.Query().Get("nickname"))
		if nickname == "" {
			writeJSONError(w, http.StatusBadRequest, "nickname is required for student role")
			return
		}
		if len(nickname) > 64 {
			nickname = nickname[:64]
		}
		clientID = strings.TrimSpace(r.URL.Query().Get("client_id"))
		if clientID == "" {
			clientID = strings.TrimSpace(r.URL.Query().Get("reconnect_token"))
		}
		if clientID == "" {
			clientID = strings.TrimSpace(r.URL.Query().Get("participant_id"))
		}
		if clientID == "" {
			clientID = uuid.NewString()
		}

		// Optional student authentication: attach user_id when a valid JWT is supplied,
		// while preserving zero-auth guest joining when no token is provided.
		token := strings.TrimSpace(r.URL.Query().Get("token"))
		if token == "" {
			authHeader := r.Header.Get("Authorization")
			if parts := strings.SplitN(authHeader, " ", 2); len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				token = strings.TrimSpace(parts[1])
			}
		}
		if token != "" {
			if claims, err := h.tokenService.ValidateToken(token); err == nil && claims.UserID != "" {
				uid := claims.UserID
				authUserID = &uid
			}
		}

	default:
		writeJSONError(w, http.StatusBadRequest, "role query parameter must be 'host' or 'student'")
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	client := NewClient(room, conn, role, clientID, nickname)
	client.userID = authUserID

	select {
	case room.register <- client:
	case <-room.done:
		_ = conn.Close()
		return
	}

	go client.writePump()
	go client.readPump()
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
