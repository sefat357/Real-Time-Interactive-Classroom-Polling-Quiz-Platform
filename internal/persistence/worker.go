package persistence

import (
	"context"
	"database/sql"
	"log"
	"sync"
	"time"

	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

const (
	defaultBufferSize    = 1024
	defaultBatchSize     = 50
	defaultFlushInterval = 200 * time.Millisecond
)

type eventKind uint8

const (
	eventParticipantJoin eventKind = iota + 1
	eventResponse
	eventQA
	eventSessionEnd
	eventFlush
)

type persistEvent struct {
	kind        eventKind
	participant models.Participant
	response    models.Response
	qa          models.QAQuestion
	sessionEnd  ws.SessionEndSummary
	flushDone   chan error
}

// AsyncWorker implements ws.PersistenceSink by buffering room events and
// batch-writing them to SQLite in a single background goroutine.
type AsyncWorker struct {
	db            *sql.DB
	batchSize     int
	flushInterval time.Duration

	mu     sync.RWMutex
	closed bool
	events chan persistEvent
	done   chan struct{}
}

// NewAsyncWorker creates and starts a background persistence worker.
func NewAsyncWorker(db *sql.DB) *AsyncWorker {
	w := &AsyncWorker{
		db:            db,
		batchSize:     defaultBatchSize,
		flushInterval: defaultFlushInterval,
		events:        make(chan persistEvent, defaultBufferSize),
		done:          make(chan struct{}),
	}
	go w.run()
	return w
}

// OnParticipantJoin enqueues a student join/reconnect event without blocking the caller.
func (w *AsyncWorker) OnParticipantJoin(p models.Participant) {
	w.enqueue(persistEvent{
		kind:        eventParticipantJoin,
		participant: p,
	})
}

// OnResponse enqueues a student response without blocking the caller.
func (w *AsyncWorker) OnResponse(resp models.Response) {
	w.enqueue(persistEvent{
		kind:     eventResponse,
		response: resp,
	})
}

// OnQAEvent enqueues a Q&A creation, upvote toggle, or answered toggle without blocking.
func (w *AsyncWorker) OnQAEvent(qa models.QAQuestion) {
	w.enqueue(persistEvent{
		kind: eventQA,
		qa:   qa,
	})
}

// OnSessionEnd enqueues session completion metadata and triggers an immediate flush.
func (w *AsyncWorker) OnSessionEnd(summary ws.SessionEndSummary) {
	w.enqueue(persistEvent{
		kind:       eventSessionEnd,
		sessionEnd: summary,
	})
}

// Flush blocks until all previously queued events have been committed.
func (w *AsyncWorker) Flush(ctx context.Context) error {
	done := make(chan error, 1)
	w.mu.RLock()
	if w.closed {
		w.mu.RUnlock()
		select {
		case <-w.done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	select {
	case w.events <- persistEvent{kind: eventFlush, flushDone: done}:
		w.mu.RUnlock()
	case <-ctx.Done():
		w.mu.RUnlock()
		return ctx.Err()
	case <-w.done:
		w.mu.RUnlock()
		return nil
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-w.done:
		return nil
	}
}

func (w *AsyncWorker) enqueue(ev persistEvent) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if w.closed {
		return
	}

	select {
	case w.events <- ev:
	default:
		log.Printf("[WARN] persistence buffer full (%d); dropping event kind=%d", cap(w.events), ev.kind)
	}
}

// Shutdown closes the event queue and waits for all buffered events to flush to SQLite.
func (w *AsyncWorker) Shutdown(ctx context.Context) error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.events)
	}
	w.mu.Unlock()

	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *AsyncWorker) run() {
	defer close(w.done)

	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	batch := make([]persistEvent, 0, w.batchSize)

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := w.flushBatch(batch); err != nil {
			log.Printf("[ERROR] persistence batch flush failed (%d items): %v", len(batch), err)
			return err
		}
		batch = batch[:0]
		return nil
	}

	for {
		select {
		case ev, ok := <-w.events:
			if !ok {
				_ = flush()
				return
			}
			if ev.kind == eventFlush {
				ev.flushDone <- flush()
				continue
			}
			batch = append(batch, ev)
			if ev.kind == eventSessionEnd || len(batch) >= w.batchSize {
				_ = flush()
			}

		case <-ticker.C:
			_ = flush()
		}
	}
}

func (w *AsyncWorker) flushBatch(batch []persistEvent) error {
	tx, err := w.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const upsertParticipantSQL = `
		INSERT INTO participants (
			id, session_id, client_id, user_id, nickname, score, joined_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id, client_id) DO UPDATE SET
			nickname = excluded.nickname,
			user_id = COALESCE(participants.user_id, excluded.user_id)
	`

	const insertRespSQL = `
		INSERT INTO responses (
			id, session_id, question_id, student_id, student_nickname,
			selected_option_id, is_correct, response_time_ms, score_awarded, submitted_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id, question_id, student_id) DO NOTHING
	`

	const upsertQASQL = `
		INSERT INTO qa_questions (
			id, session_id, student_id, student_nickname, content, upvotes, is_answered, created_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			upvotes = excluded.upvotes,
			is_answered = excluded.is_answered
	`

	const completeSessionSQL = `
		UPDATE sessions
		SET status = 'COMPLETED', ended_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`

	const updateParticipantScoreSQL = `
		UPDATE participants
		SET score = ?
		WHERE session_id = ? AND client_id = ?
	`

	for _, ev := range batch {
		switch ev.kind {
		case eventParticipantJoin:
			p := ev.participant
			var uid any
			if p.UserID != nil {
				uid = *p.UserID
			}
			if _, err := tx.Exec(upsertParticipantSQL,
				p.ID,
				p.SessionID,
				p.ClientID,
				uid,
				p.Nickname,
				p.Score,
				p.JoinedAt.UTC(),
			); err != nil {
				return err
			}

		case eventResponse:
			r := ev.response
			var optID any
			if r.SelectedOptionID != nil {
				optID = *r.SelectedOptionID
			}
			if _, err := tx.Exec(insertRespSQL,
				r.ID,
				r.SessionID,
				r.QuestionID,
				r.StudentID,
				r.StudentNickname,
				optID,
				r.IsCorrect,
				r.ResponseTimeMS,
				r.ScoreAwarded,
				r.SubmittedAt.UTC(),
			); err != nil {
				return err
			}

		case eventQA:
			q := ev.qa
			if _, err := tx.Exec(upsertQASQL,
				q.ID,
				q.SessionID,
				q.StudentID,
				q.StudentNickname,
				q.Content,
				q.Upvotes,
				q.IsAnswered,
				q.CreatedAt.UTC(),
			); err != nil {
				return err
			}

		case eventSessionEnd:
			if _, err := tx.Exec(completeSessionSQL, ev.sessionEnd.SessionID); err != nil {
				return err
			}
			for _, entry := range ev.sessionEnd.Leaderboard {
				if _, err := tx.Exec(updateParticipantScoreSQL, entry.Score, ev.sessionEnd.SessionID, entry.ClientID); err != nil {
					return err
				}
			}
		}
	}

	return tx.Commit()
}
