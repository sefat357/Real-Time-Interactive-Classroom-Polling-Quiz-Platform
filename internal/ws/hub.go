package ws

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

var (
	// ErrRoomNotFound is returned when a PIN does not match an active room.
	ErrRoomNotFound = errors.New("room not found")
)

// Hub manages all active in-memory Rooms indexed by their 6-digit PIN.
type Hub struct {
	mu    sync.RWMutex
	rooms map[string]*Room
	sink  PersistenceSink
}

// NewHub creates a central Hub with an optional PersistenceSink.
func NewHub(sink PersistenceSink) *Hub {
	if sink == nil {
		sink = NoopSink{}
	}
	return &Hub{
		rooms: make(map[string]*Room),
		sink:  sink,
	}
}

// CreateRoom allocates a collision-free 6-digit PIN, creates an isolated Room, and starts its event loop.
func (h *Hub) CreateRoom(sessionID string, quiz *models.Quiz, instructorID string) (*Room, error) {
	if quiz == nil {
		return nil, errors.New("quiz cannot be nil")
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	pin, err := h.generateUniquePINLocked()
	if err != nil {
		return nil, err
	}

	room := newRoom(sessionID, quiz, instructorID, pin, h.sink)
	h.rooms[pin] = room
	go room.run()

	return room, nil
}

// GetRoom retrieves an active Room by its 6-digit PIN.
func (h *Hub) GetRoom(pin string) (*Room, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	room, ok := h.rooms[pin]
	return room, ok
}

// RemoveRoom stops a Room and removes it from the Hub registry.
func (h *Hub) RemoveRoom(pin string) {
	h.mu.Lock()
	room, ok := h.rooms[pin]
	if ok {
		delete(h.rooms, pin)
	}
	h.mu.Unlock()

	if ok && room != nil {
		room.Stop()
		<-room.done
	}
}

// Shutdown gracefully stops all active Rooms, waiting until they exit or ctx expires.
func (h *Hub) Shutdown(ctx context.Context) error {
	h.mu.Lock()
	rooms := make([]*Room, 0, len(h.rooms))
	for pin, room := range h.rooms {
		rooms = append(rooms, room)
		delete(h.rooms, pin)
	}
	h.mu.Unlock()

	for _, room := range rooms {
		room.Stop()
	}

	for _, room := range rooms {
		select {
		case <-room.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// ActiveRoomCount returns the number of currently registered rooms.
func (h *Hub) ActiveRoomCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms)
}

// Flush waits until all persistence events queued before the call are committed.
func (h *Hub) Flush(ctx context.Context) error {
	if flusher, ok := h.sink.(interface{ Flush(context.Context) error }); ok {
		return flusher.Flush(ctx)
	}
	return nil
}

// SetSessionAnswersRevealed updates and broadcasts the visibility state for a tracked session.
func (h *Hub) SetSessionAnswersRevealed(sessionID string, revealed bool) bool {
	h.mu.RLock()
	var target *Room
	for _, room := range h.rooms {
		if room.SessionID() == sessionID {
			target = room
			break
		}
	}
	h.mu.RUnlock()
	if target == nil {
		return false
	}
	return target.SetAnswersRevealed(revealed)
}

func (h *Hub) generateUniquePINLocked() (string, error) {
	const maxAttempts = 1000
	pinRange := big.NewInt(900000) // [0, 899999] + 100000 => [100000, 999999]

	for i := 0; i < maxAttempts; i++ {
		n, err := rand.Int(rand.Reader, pinRange)
		if err != nil {
			return "", fmt.Errorf("failed to generate random PIN: %w", err)
		}
		pin := fmt.Sprintf("%06d", 100000+n.Int64())
		if _, exists := h.rooms[pin]; !exists {
			return pin, nil
		}
	}
	return "", errors.New("exhausted attempts to generate unique 6-digit PIN")
}
