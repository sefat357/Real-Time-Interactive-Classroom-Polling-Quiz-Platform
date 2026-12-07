package ws

import (
	"time"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

// SessionEndSummary captures final session state for asynchronous persistence.
type SessionEndSummary struct {
	SessionID   string
	QuizID      string
	PIN         string
	Status      string
	StartedAt   time.Time
	EndedAt     time.Time
	Leaderboard []LeaderboardEntry
	Responses   []models.Response
	QAItems     []models.QAQuestion
}

// PersistenceSink defines asynchronous callbacks invoked by a Room on state mutations.
// Implementations must be non-blocking so the room event loop never stalls on disk I/O.
type PersistenceSink interface {
	OnParticipantJoin(p models.Participant)
	OnResponse(resp models.Response)
	OnQAEvent(qa models.QAQuestion)
	OnSessionEnd(summary SessionEndSummary)
}

// NoopSink is the default no-op PersistenceSink used when async DB persistence is not attached.
type NoopSink struct{}

// OnParticipantJoin implements PersistenceSink.
func (NoopSink) OnParticipantJoin(models.Participant) {}

// OnResponse implements PersistenceSink.
func (NoopSink) OnResponse(models.Response) {}

// OnQAEvent implements PersistenceSink.
func (NoopSink) OnQAEvent(models.QAQuestion) {}

// OnSessionEnd implements PersistenceSink.
func (NoopSink) OnSessionEnd(SessionEndSummary) {}
