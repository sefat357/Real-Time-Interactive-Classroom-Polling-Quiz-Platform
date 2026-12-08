package ws

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/models"
)

type participantState struct {
	ClientID      string
	UserID        *string
	Nickname      string
	Score         int
	CorrectCount  int
	TotalAnswered int
	Connected     bool
}

type qaState struct {
	ID              string
	SessionID       string
	StudentID       string
	StudentNickname string
	Content         string
	Upvotes         int
	Upvoters        map[string]bool
	IsAnswered      bool
	CreatedAt       time.Time
}

type answerRevealUpdate struct {
	revealed bool
	done     chan bool
}

// Room encapsulates an isolated live quiz session with a single-goroutine event loop.
type Room struct {
	sessionID    string
	quiz         *models.Quiz
	instructorID string
	pin          string
	sink         PersistenceSink
	startedAt    time.Time
	tickInterval time.Duration

	mu                   sync.RWMutex
	status               string
	answersRevealed      bool
	currentQuestionIndex int
	remainingSec         int
	questionStartedAt    time.Time
	tallies              map[string]int
	participants         map[string]*participantState
	responses            map[string]map[string]*models.Response // questionID -> clientID -> Response
	allResponses         []models.Response
	qaItems              map[string]*qaState

	// Event loop channels and state (clients map owned strictly by r.run)
	clients       map[*Client]bool
	register      chan *Client
	unregister    chan *Client
	inbound       chan clientMessage
	revealUpdates chan answerRevealUpdate
	stop          chan struct{}
	done          chan struct{}
	stopOnce      sync.Once
}

func newRoom(sessionID string, quiz *models.Quiz, instructorID, pin string, sink PersistenceSink) *Room {
	if sink == nil {
		sink = NoopSink{}
	}
	return &Room{
		sessionID:            sessionID,
		quiz:                 quiz,
		instructorID:         instructorID,
		pin:                  pin,
		sink:                 sink,
		startedAt:            time.Now().UTC(),
		tickInterval:         time.Second,
		status:               StatusLobby,
		currentQuestionIndex: -1,
		tallies:              make(map[string]int),
		participants:         make(map[string]*participantState),
		responses:            make(map[string]map[string]*models.Response),
		allResponses:         make([]models.Response, 0),
		qaItems:              make(map[string]*qaState),
		clients:              make(map[*Client]bool),
		register:             make(chan *Client, 64),
		unregister:           make(chan *Client, 64),
		inbound:              make(chan clientMessage, 256),
		revealUpdates:        make(chan answerRevealUpdate),
		stop:                 make(chan struct{}),
		done:                 make(chan struct{}),
	}
}

// PIN returns the room's 6-digit join PIN.
func (r *Room) PIN() string {
	return r.pin
}

// SessionID returns the room's database session UUID.
func (r *Room) SessionID() string {
	return r.sessionID
}

// InstructorID returns the owner instructor's user ID.
func (r *Room) InstructorID() string {
	return r.instructorID
}

// Stop signals the Room's event loop to terminate cleanly.
func (r *Room) Stop() {
	r.stopOnce.Do(func() {
		close(r.stop)
	})
}

// Done returns a channel that closes when the Room's event loop exits.
func (r *Room) Done() <-chan struct{} {
	return r.done
}

// StatusSummary returns a thread-safe lightweight snapshot for REST validation.
func (r *Room) StatusSummary() RoomStatusSummary {
	r.mu.RLock()
	defer r.mu.RUnlock()

	count := 0
	for _, p := range r.participants {
		if p.Connected {
			count++
		}
	}

	return RoomStatusSummary{
		SessionID:        r.sessionID,
		QuizTitle:        r.quiz.Title,
		PIN:              r.pin,
		Status:           r.status,
		ParticipantCount: count,
	}
}

// SetTickInterval configures the server ticker interval (primarily for tests before starting or via helper).
// Must only be called before any question is started.
func (r *Room) SetTickInterval(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d > 0 {
		r.tickInterval = d
	}
}

func (r *Room) run() {
	defer close(r.done)

	var ticker *time.Ticker
	var tickCh <-chan time.Time

	stopTicker := func() {
		if ticker != nil {
			ticker.Stop()
			ticker = nil
		}
		tickCh = nil
	}
	defer stopTicker()

	startTicker := func() {
		stopTicker()
		r.mu.RLock()
		interval := r.tickInterval
		r.mu.RUnlock()
		ticker = time.NewTicker(interval)
		tickCh = ticker.C
	}

	for {
		select {
		case <-r.stop:
			stopTicker()
			closing := make([]*Client, 0, len(r.clients))
			for c := range r.clients {
				delete(r.clients, c)
				c.closeSend()
				closing = append(closing, c)
			}
			deadline := time.NewTimer(250 * time.Millisecond)
			timedOut := false
			for _, c := range closing {
				if !timedOut && c.writeStarted.Load() && c.writeDone != nil {
					select {
					case <-c.writeDone:
					case <-deadline.C:
						timedOut = true
					}
				}
				if c.conn != nil {
					_ = c.conn.Close()
				}
			}
			deadline.Stop()
			return

		case client := <-r.register:
			r.handleRegister(client)

		case client := <-r.unregister:
			r.handleUnregister(client)

		case msg := <-r.inbound:
			r.handleInbound(msg, startTicker, stopTicker)

		case update := <-r.revealUpdates:
			update.done <- r.handleAnswersRevealed(update.revealed)

		case <-tickCh:
			r.handleTick(stopTicker)
		}
	}
}

// SetAnswersRevealed updates reveal state on the room event loop and waits for its broadcast.
func (r *Room) SetAnswersRevealed(revealed bool) bool {
	update := answerRevealUpdate{revealed: revealed, done: make(chan bool, 1)}
	select {
	case r.revealUpdates <- update:
	case <-r.done:
		return false
	}
	select {
	case ok := <-update.done:
		return ok
	case <-r.done:
		return false
	}
}

func (r *Room) handleAnswersRevealed(revealed bool) bool {
	r.mu.Lock()
	if r.status != StatusCompleted {
		r.mu.Unlock()
		return false
	}
	r.answersRevealed = revealed
	r.mu.Unlock()

	data, err := marshalEnvelope(MsgAnswersRevealed, AnswersRevealedPayload{
		SessionID:       r.sessionID,
		AnswersRevealed: revealed,
	})
	if err != nil {
		return false
	}
	r.broadcast(data)
	return true
}

func (r *Room) handleRegister(c *Client) {
	var participantBroadcast []byte
	var roomStateBytes []byte
	var participantModel *models.Participant

	r.mu.Lock()
	if c.role == RoleStudent {
		normalizedNick := strings.TrimSpace(c.nickname)
		for _, existing := range r.participants {
			if existing.ClientID != c.clientID && existing.Connected && strings.EqualFold(strings.TrimSpace(existing.Nickname), normalizedNick) {
				r.mu.Unlock()
				r.sendError(c, "DUPLICATE_NICKNAME", "That nickname is already in use in this session. Please choose another.")
				c.closeSend()
				return
			}
		}

		var pState *participantState
		if existing, ok := r.participants[c.clientID]; ok {
			if normalizedNick != "" {
				existing.Nickname = normalizedNick
			}
			if existing.UserID == nil && c.userID != nil {
				existing.UserID = c.userID
			}
			existing.Connected = true
			pState = existing
		} else {
			pState = &participantState{
				ClientID:  c.clientID,
				UserID:    c.userID,
				Nickname:  normalizedNick,
				Connected: true,
			}
			r.participants[c.clientID] = pState
		}
		participantModel = &models.Participant{
			ID:        uuid.NewString(),
			SessionID: r.sessionID,
			ClientID:  pState.ClientID,
			UserID:    pState.UserID,
			Nickname:  pState.Nickname,
			Score:     pState.Score,
			JoinedAt:  time.Now().UTC(),
		}
		partUpdate := r.buildParticipantUpdateLocked()
		participantBroadcast, _ = marshalEnvelope(MsgParticipantUpdate, partUpdate)
	}
	statePayload := r.buildRoomStateLocked(c)
	roomStateBytes, _ = marshalEnvelope(MsgRoomState, statePayload)
	r.mu.Unlock()

	r.clients[c] = true

	if participantModel != nil {
		r.sink.OnParticipantJoin(*participantModel)
	}
	if roomStateBytes != nil {
		r.sendToClient(c, roomStateBytes)
	}
	if participantBroadcast != nil {
		r.broadcast(participantBroadcast)
	}
}

func (r *Room) handleUnregister(c *Client) {
	if _, ok := r.clients[c]; !ok {
		return
	}
	delete(r.clients, c)
	c.closeSend()

	if c.role != RoleStudent {
		return
	}

	// Check if another active WebSocket exists for the same clientID (e.g. page refresh race)
	stillConnected := false
	for other := range r.clients {
		if other.role == RoleStudent && other.clientID == c.clientID {
			stillConnected = true
			break
		}
	}

	if !stillConnected {
		var participantBroadcast []byte
		r.mu.Lock()
		if p, exists := r.participants[c.clientID]; exists {
			p.Connected = false
			partUpdate := r.buildParticipantUpdateLocked()
			participantBroadcast, _ = marshalEnvelope(MsgParticipantUpdate, partUpdate)
		}
		r.mu.Unlock()

		if participantBroadcast != nil {
			r.broadcast(participantBroadcast)
		}
	}
}

func (r *Room) evictClient(c *Client) {
	if _, ok := r.clients[c]; !ok {
		return
	}
	delete(r.clients, c)
	c.closeSend()
	_ = c.conn.Close()

	if c.role != RoleStudent {
		return
	}

	stillConnected := false
	for other := range r.clients {
		if other.role == RoleStudent && other.clientID == c.clientID {
			stillConnected = true
			break
		}
	}

	if !stillConnected {
		r.mu.Lock()
		if p, exists := r.participants[c.clientID]; exists {
			p.Connected = false
		}
		r.mu.Unlock()
	}
}

func (r *Room) handleInbound(msg clientMessage, startTicker func(), stopTicker func()) {
	c := msg.client
	env := msg.envelope

	if env.Type == internalInvalidJSONType {
		r.sendError(c, "INVALID_JSON", msg.rawErr)
		return
	}

	switch env.Type {
	case MsgStartQuestion:
		if !r.requireHost(c) {
			return
		}
		var payload StartQuestionPayload
		if len(env.Payload) > 0 {
			if err := json.Unmarshal(env.Payload, &payload); err != nil {
				r.sendError(c, "INVALID_PAYLOAD", "invalid START_QUESTION payload")
				return
			}
		}
		r.handleStartQuestion(c, payload, startTicker)

	case MsgCloseQuestion, MsgRevealQuestion:
		if !r.requireHost(c) {
			return
		}
		r.handleCloseQuestion(c, stopTicker)

	case MsgNextQuestion:
		if !r.requireHost(c) {
			return
		}
		r.handleNextQuestion(c, startTicker, stopTicker)

	case MsgEndSession:
		if !r.requireHost(c) {
			return
		}
		r.handleEndSession(c, stopTicker)

	case MsgQAMarkAnswered:
		if !r.requireHost(c) {
			return
		}
		var payload QAMarkAnsweredPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			r.sendError(c, "INVALID_PAYLOAD", "invalid QA_MARK_ANSWERED payload")
			return
		}
		r.handleQAMarkAnswered(c, payload)

	case MsgSubmitAnswer:
		var payload SubmitAnswerPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			r.sendError(c, "INVALID_PAYLOAD", "invalid SUBMIT_ANSWER payload")
			return
		}
		r.handleSubmitAnswer(c, payload)

	case MsgLeaveSession:
		if c.role != RoleStudent {
			r.sendError(c, "STUDENT_ONLY", "only student participants can leave a session")
			return
		}
		r.handleUnregister(c)
		_ = c.conn.Close()

	case MsgQASubmit:
		var payload QASubmitPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			r.sendError(c, "INVALID_PAYLOAD", "invalid QA_SUBMIT payload")
			return
		}
		r.handleQASubmit(c, payload)

	case MsgQAUpvote:
		var payload QAUpvotePayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			r.sendError(c, "INVALID_PAYLOAD", "invalid QA_UPVOTE payload")
			return
		}
		r.handleQAUpvote(c, payload)

	default:
		r.sendError(c, "UNKNOWN_MESSAGE_TYPE", "unsupported message type: "+env.Type)
	}
}

func (r *Room) requireHost(c *Client) bool {
	if c.role != RoleHost {
		r.sendError(c, "UNAUTHORIZED", "host privileges required for this action")
		return false
	}
	return true
}

func (r *Room) handleStartQuestion(c *Client, payload StartQuestionPayload, startTicker func()) {
	r.mu.Lock()
	if r.status == StatusCompleted {
		r.mu.Unlock()
		r.sendError(c, "SESSION_COMPLETED", "session has already completed")
		return
	}
	if len(r.quiz.Questions) == 0 {
		r.mu.Unlock()
		r.sendError(c, "NO_QUESTIONS", "quiz contains no questions")
		return
	}

	targetIdx := 0
	if payload.QuestionIndex != nil {
		targetIdx = *payload.QuestionIndex
	} else if r.currentQuestionIndex >= 0 {
		if r.status == StatusQuestionActive {
			r.mu.Unlock()
			r.sendError(c, "QUESTION_ALREADY_ACTIVE", "a question is already active")
			return
		}
		targetIdx = r.currentQuestionIndex + 1
	}

	if targetIdx < 0 || targetIdx >= len(r.quiz.Questions) {
		r.mu.Unlock()
		r.sendError(c, "INVALID_QUESTION_INDEX", "question index out of range")
		return
	}

	startedPayload := r.activateQuestionLocked(targetIdx)
	r.mu.Unlock()

	startTicker()

	if data, err := marshalEnvelope(MsgQuestionStarted, startedPayload); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) handleNextQuestion(c *Client, startTicker func(), stopTicker func()) {
	r.mu.Lock()
	if r.status == StatusCompleted {
		r.mu.Unlock()
		r.sendError(c, "SESSION_COMPLETED", "session has already completed")
		return
	}

	nextIdx := r.currentQuestionIndex + 1
	if nextIdx >= len(r.quiz.Questions) {
		endPayload, summary := r.completeSessionLocked()
		r.mu.Unlock()

		stopTicker()
		r.sink.OnSessionEnd(summary)
		if data, err := marshalEnvelope(MsgSessionEnd, endPayload); err == nil {
			r.broadcast(data)
		}
		return
	}

	startedPayload := r.activateQuestionLocked(nextIdx)
	r.mu.Unlock()

	startTicker()

	if data, err := marshalEnvelope(MsgQuestionStarted, startedPayload); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) handleCloseQuestion(c *Client, stopTicker func()) {
	r.mu.Lock()
	if r.status != StatusQuestionActive {
		r.mu.Unlock()
		r.sendError(c, "INVALID_STATE", "no active question to close")
		return
	}

	closedPayload := r.closeQuestionLocked()
	r.mu.Unlock()

	stopTicker()

	if data, err := marshalEnvelope(MsgQuestionClosed, closedPayload); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) handleEndSession(c *Client, stopTicker func()) {
	r.mu.Lock()
	if r.status == StatusCompleted {
		r.mu.Unlock()
		r.sendError(c, "SESSION_COMPLETED", "session is already completed")
		return
	}
	endPayload, summary := r.completeSessionLocked()
	r.mu.Unlock()

	stopTicker()
	r.sink.OnSessionEnd(summary)

	if data, err := marshalEnvelope(MsgSessionEnd, endPayload); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) handleTick(stopTicker func()) {
	r.mu.Lock()
	if r.status != StatusQuestionActive || r.currentQuestionIndex < 0 || r.currentQuestionIndex >= len(r.quiz.Questions) {
		r.mu.Unlock()
		stopTicker()
		return
	}

	q := r.quiz.Questions[r.currentQuestionIndex]
	if r.remainingSec > 0 {
		r.remainingSec--
	}

	tickPayload := TimerTickPayload{
		QuestionID:   q.ID,
		RemainingSec: r.remainingSec,
		TotalSec:     q.TimeLimitSec,
	}

	var closedPayload *QuestionClosedPayload
	shouldClose := r.remainingSec <= 0
	if shouldClose {
		closed := r.closeQuestionLocked()
		closedPayload = &closed
	}
	r.mu.Unlock()

	if tickBytes, err := marshalEnvelope(MsgTimerTick, tickPayload); err == nil {
		r.broadcast(tickBytes)
	}

	if shouldClose {
		stopTicker()
		if closedPayload != nil {
			if data, err := marshalEnvelope(MsgQuestionClosed, closedPayload); err == nil {
				r.broadcast(data)
			}
		}
	}
}

func (r *Room) handleSubmitAnswer(c *Client, payload SubmitAnswerPayload) {
	if c.role != RoleStudent {
		r.sendError(c, "STUDENT_ONLY", "only student participants can submit answers")
		return
	}

	now := time.Now()

	r.mu.Lock()
	if r.status != StatusQuestionActive || r.currentQuestionIndex < 0 || r.currentQuestionIndex >= len(r.quiz.Questions) {
		r.mu.Unlock()
		r.sendError(c, "QUESTION_NOT_ACTIVE", "submissions are only accepted while a question is active")
		return
	}

	q := r.quiz.Questions[r.currentQuestionIndex]
	if payload.QuestionID != "" && payload.QuestionID != q.ID {
		r.mu.Unlock()
		r.sendError(c, "INVALID_QUESTION", "submitted question_id does not match active question")
		return
	}

	qResponses := r.responses[q.ID]
	if qResponses == nil {
		qResponses = make(map[string]*models.Response)
		r.responses[q.ID] = qResponses
	}
	if _, alreadyAnswered := qResponses[c.clientID]; alreadyAnswered {
		r.mu.Unlock()
		r.sendError(c, "ALREADY_ANSWERED", "answer already submitted for this question")
		return
	}

	// Validate selected option belongs to current question
	var chosenOpt *models.Option
	hasCorrectOption := false
	for i := range q.Options {
		if q.Options[i].IsCorrect {
			hasCorrectOption = true
		}
		if q.Options[i].ID == payload.OptionID {
			chosenOpt = &q.Options[i]
		}
	}
	if chosenOpt == nil {
		r.mu.Unlock()
		r.sendError(c, "INVALID_OPTION", "selected option does not belong to the active question")
		return
	}

	// Compute elapsed time strictly from server timestamp clamped to [0, T]
	timeLimitSec := float64(q.TimeLimitSec)
	if timeLimitSec <= 0 {
		timeLimitSec = 30
	}
	elapsed := now.Sub(r.questionStartedAt)
	elapsedSec := elapsed.Seconds()
	if elapsedSec < 0 {
		elapsedSec = 0
	}
	if elapsedSec > timeLimitSec {
		elapsedSec = timeLimitSec
	}
	responseTimeMS := int(elapsed.Milliseconds())
	if responseTimeMS < 0 {
		responseTimeMS = 0
	}

	isCorrect := hasCorrectOption && chosenOpt.IsCorrect
	scoreAwarded := 0
	if isCorrect {
		basePoints := float64(q.Points)
		if basePoints <= 0 {
			basePoints = 1000
		}
		scoreAwarded = int(math.Round(basePoints * (0.5 + 0.5*((timeLimitSec-elapsedSec)/timeLimitSec))))
	}

	selectedID := chosenOpt.ID
	resp := models.Response{
		ID:               uuid.NewString(),
		SessionID:        r.sessionID,
		QuestionID:       q.ID,
		StudentID:        c.clientID,
		StudentNickname:  c.nickname,
		SelectedOptionID: &selectedID,
		IsCorrect:        isCorrect,
		ResponseTimeMS:   responseTimeMS,
		ScoreAwarded:     scoreAwarded,
		SubmittedAt:      now.UTC(),
	}
	qResponses[c.clientID] = &resp
	r.allResponses = append(r.allResponses, resp)

	// Update tallies & participant score
	r.tallies[chosenOpt.ID]++
	if p, ok := r.participants[c.clientID]; ok {
		p.Score += scoreAwarded
		p.TotalAnswered++
		if isCorrect {
			p.CorrectCount++
		}
	}

	ackPayload := AnswerAckPayload{
		QuestionID:     q.ID,
		OptionID:       chosenOpt.ID,
		Accepted:       true,
		ResponseTimeMS: responseTimeMS,
	}
	tallyPayload := TallyUpdatePayload{
		QuestionID:       q.ID,
		Tallies:          copyIntMap(r.tallies),
		TotalResponses:   len(qResponses),
		ParticipantCount: r.connectedParticipantCountLocked(),
	}
	r.mu.Unlock()

	r.sink.OnResponse(resp)

	if ackBytes, err := marshalEnvelope(MsgAnswerAck, ackPayload); err == nil {
		r.sendToClient(c, ackBytes)
	}
	if tallyBytes, err := marshalEnvelope(MsgTallyUpdate, tallyPayload); err == nil {
		r.broadcast(tallyBytes)
	}
}

func (r *Room) handleQASubmit(c *Client, payload QASubmitPayload) {
	content := strings.TrimSpace(payload.Content)
	if content == "" {
		r.sendError(c, "INVALID_QA", "Q&A content cannot be empty")
		return
	}
	if len(content) > 500 {
		r.sendError(c, "INVALID_QA", "Q&A content exceeds 500 characters")
		return
	}

	now := time.Now().UTC()
	item := &qaState{
		ID:              uuid.NewString(),
		SessionID:       r.sessionID,
		StudentID:       c.clientID,
		StudentNickname: c.nickname,
		Content:         content,
		Upvotes:         0,
		Upvoters:        make(map[string]bool),
		IsAnswered:      false,
		CreatedAt:       now,
	}

	r.mu.Lock()
	r.qaItems[item.ID] = item
	qaModel := toModelQA(item)
	qaList := r.buildSortedQAListLocked()
	r.mu.Unlock()

	r.sink.OnQAEvent(qaModel)

	if data, err := marshalEnvelope(MsgQAUpdate, QAUpdatePayload{Items: qaList}); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) handleQAUpvote(c *Client, payload QAUpvotePayload) {
	if strings.TrimSpace(payload.QAID) == "" {
		r.sendError(c, "INVALID_QA", "qa_id is required")
		return
	}

	r.mu.Lock()
	item, ok := r.qaItems[payload.QAID]
	if !ok {
		r.mu.Unlock()
		r.sendError(c, "QA_NOT_FOUND", "Q&A item not found")
		return
	}

	if item.Upvoters[c.clientID] {
		delete(item.Upvoters, c.clientID)
		if item.Upvotes > 0 {
			item.Upvotes--
		}
	} else {
		item.Upvoters[c.clientID] = true
		item.Upvotes++
	}

	qaModel := toModelQA(item)
	qaList := r.buildSortedQAListLocked()
	r.mu.Unlock()

	r.sink.OnQAEvent(qaModel)

	if data, err := marshalEnvelope(MsgQAUpdate, QAUpdatePayload{Items: qaList}); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) handleQAMarkAnswered(c *Client, payload QAMarkAnsweredPayload) {
	if strings.TrimSpace(payload.QAID) == "" {
		r.sendError(c, "INVALID_QA", "qa_id is required")
		return
	}

	r.mu.Lock()
	item, ok := r.qaItems[payload.QAID]
	if !ok {
		r.mu.Unlock()
		r.sendError(c, "QA_NOT_FOUND", "Q&A item not found")
		return
	}

	answered := true
	if payload.IsAnswered != nil {
		answered = *payload.IsAnswered
	}
	item.IsAnswered = answered

	qaModel := toModelQA(item)
	qaList := r.buildSortedQAListLocked()
	r.mu.Unlock()

	r.sink.OnQAEvent(qaModel)

	if data, err := marshalEnvelope(MsgQAUpdate, QAUpdatePayload{Items: qaList}); err == nil {
		r.broadcast(data)
	}
}

func (r *Room) activateQuestionLocked(index int) QuestionStartedPayload {
	r.currentQuestionIndex = index
	q := r.quiz.Questions[index]

	timeLimit := q.TimeLimitSec
	if timeLimit <= 0 {
		timeLimit = 30
	}

	r.status = StatusQuestionActive
	r.remainingSec = timeLimit
	r.questionStartedAt = time.Now()
	r.tallies = make(map[string]int, len(q.Options))
	for _, opt := range q.Options {
		r.tallies[opt.ID] = 0
	}
	if _, exists := r.responses[q.ID]; !exists {
		r.responses[q.ID] = make(map[string]*models.Response)
	}

	return QuestionStartedPayload{
		QuestionIndex:  index,
		TotalQuestions: len(r.quiz.Questions),
		RemainingSec:   timeLimit,
		Question:       toPublicQuestion(q),
	}
}

func (r *Room) closeQuestionLocked() QuestionClosedPayload {
	r.status = StatusQuestionClosed
	r.remainingSec = 0

	q := r.quiz.Questions[r.currentQuestionIndex]
	totalResp := len(r.responses[q.ID])
	return QuestionClosedPayload{
		QuestionID:     q.ID,
		QuestionIndex:  r.currentQuestionIndex,
		Tallies:        copyIntMap(r.tallies),
		TotalResponses: totalResp,
	}
}

func (r *Room) completeSessionLocked() (SessionEndPayload, SessionEndSummary) {
	r.status = StatusCompleted
	r.remainingSec = 0
	endedAt := time.Now().UTC()

	leaderboard := r.buildLeaderboardLocked()
	qaList := r.buildSortedQAListLocked()

	qaModels := make([]models.QAQuestion, 0, len(r.qaItems))
	for _, item := range r.qaItems {
		qaModels = append(qaModels, toModelQA(item))
	}

	responsesCopy := make([]models.Response, len(r.allResponses))
	copy(responsesCopy, r.allResponses)

	endPayload := SessionEndPayload{
		SessionID:       r.sessionID,
		PIN:             r.pin,
		AnswersRevealed: r.answersRevealed,
		Leaderboard:     leaderboard,
		QAItems:         qaList,
	}

	summary := SessionEndSummary{
		SessionID:   r.sessionID,
		QuizID:      r.quiz.ID,
		PIN:         r.pin,
		Status:      StatusCompleted,
		StartedAt:   r.startedAt,
		EndedAt:     endedAt,
		Leaderboard: leaderboard,
		Responses:   responsesCopy,
		QAItems:     qaModels,
	}

	return endPayload, summary
}

func (r *Room) buildRoomStateLocked(c *Client) RoomStatePayload {
	payload := RoomStatePayload{
		SessionID:            r.sessionID,
		QuizID:               r.quiz.ID,
		QuizTitle:            r.quiz.Title,
		PIN:                  r.pin,
		Status:               r.status,
		AnswersRevealed:      r.answersRevealed,
		Role:                 c.role,
		ClientID:             c.clientID,
		CurrentQuestionIndex: r.currentQuestionIndex,
		TotalQuestions:       len(r.quiz.Questions),
		ParticipantCount:     r.connectedParticipantCountLocked(),
		RemainingSec:         r.remainingSec,
		QAItems:              r.buildSortedQAListLocked(),
	}

	if c.role == RoleStudent {
		if p, ok := r.participants[c.clientID]; ok && r.status == StatusCompleted {
			payload.MyScore = p.Score
		}
	}

	if c.role == RoleHost {
		payload.Participants = r.buildParticipantListLocked()
	}

	if r.currentQuestionIndex >= 0 && r.currentQuestionIndex < len(r.quiz.Questions) {
		q := r.quiz.Questions[r.currentQuestionIndex]
		pubQ := toPublicQuestion(q)
		payload.CurrentQuestion = &pubQ

		if r.status == StatusQuestionActive || r.status == StatusQuestionClosed || r.status == StatusCompleted {
			payload.Tallies = copyIntMap(r.tallies)
		}

		if r.status == StatusCompleted {
			payload.Leaderboard = r.buildLeaderboardLocked()
		}
		if r.status == StatusCompleted && r.answersRevealed {
			for _, opt := range q.Options {
				if opt.IsCorrect {
					payload.CorrectOptionID = opt.ID
					break
				}
			}
		}

		if c.role == RoleStudent {
			if qResps, ok := r.responses[q.ID]; ok {
				if resp, answered := qResps[c.clientID]; answered {
					payload.HasAnswered = true
					if r.status == StatusCompleted {
						payload.MyLastPoints = resp.ScoreAwarded
					}
					if resp.SelectedOptionID != nil {
						payload.SelectedOptionID = *resp.SelectedOptionID
					}
				}
			}
		}
	} else if r.status == StatusCompleted {
		payload.Leaderboard = r.buildLeaderboardLocked()
	}

	return payload
}

func (r *Room) connectedParticipantCountLocked() int {
	count := 0
	for _, p := range r.participants {
		if p.Connected {
			count++
		}
	}
	return count
}

func (r *Room) buildParticipantListLocked() []ParticipantInfo {
	list := make([]ParticipantInfo, 0, len(r.participants))
	for _, p := range r.participants {
		score := p.Score
		if r.status != StatusCompleted {
			score = 0
		}
		list = append(list, ParticipantInfo{
			ClientID:  p.ClientID,
			Nickname:  p.Nickname,
			Score:     score,
			Connected: p.Connected,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		return list[i].Nickname < list[j].Nickname
	})
	return list
}

func (r *Room) buildParticipantUpdateLocked() ParticipantUpdatePayload {
	return ParticipantUpdatePayload{
		ParticipantCount: r.connectedParticipantCountLocked(),
		Participants:     r.buildParticipantListLocked(),
	}
}

func (r *Room) buildLeaderboardLocked() []LeaderboardEntry {
	entries := make([]LeaderboardEntry, 0, len(r.participants))
	for _, p := range r.participants {
		entries = append(entries, LeaderboardEntry{
			ClientID:      p.ClientID,
			Nickname:      p.Nickname,
			Score:         p.Score,
			CorrectCount:  p.CorrectCount,
			TotalAnswered: p.TotalAnswered,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Score != entries[j].Score {
			return entries[i].Score > entries[j].Score
		}
		if entries[i].CorrectCount != entries[j].CorrectCount {
			return entries[i].CorrectCount > entries[j].CorrectCount
		}
		if entries[i].Nickname != entries[j].Nickname {
			return entries[i].Nickname < entries[j].Nickname
		}
		return entries[i].ClientID < entries[j].ClientID
	})

	for i := range entries {
		entries[i].Rank = i + 1
	}
	return entries
}

func (r *Room) buildSortedQAListLocked() []QAItem {
	items := make([]QAItem, 0, len(r.qaItems))
	for _, item := range r.qaItems {
		upvoters := make([]string, 0, len(item.Upvoters))
		for id := range item.Upvoters {
			upvoters = append(upvoters, id)
		}
		sort.Strings(upvoters)

		items = append(items, QAItem{
			ID:              item.ID,
			SessionID:       item.SessionID,
			StudentID:       item.StudentID,
			StudentNickname: item.StudentNickname,
			Content:         item.Content,
			Upvotes:         item.Upvotes,
			UpvoterIDs:      upvoters,
			IsAnswered:      item.IsAnswered,
			CreatedAt:       item.CreatedAt,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Upvotes != items[j].Upvotes {
			return items[i].Upvotes > items[j].Upvotes
		}
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.Before(items[j].CreatedAt)
		}
		return items[i].ID < items[j].ID
	})
	return items
}

func (r *Room) sendToClient(c *Client, data []byte) {
	select {
	case c.send <- data:
	default:
		r.evictClient(c)
	}
}

func (r *Room) broadcast(data []byte) {
	for c := range r.clients {
		r.sendToClient(c, data)
	}
}

func (r *Room) sendError(c *Client, code, message string) {
	if data, err := marshalEnvelope(MsgError, ErrorPayload{Code: code, Message: message}); err == nil {
		r.sendToClient(c, data)
	}
}

func toPublicQuestion(q models.Question) PublicQuestion {
	opts := make([]PublicOption, len(q.Options))
	for i, opt := range q.Options {
		opts[i] = PublicOption{
			ID:         opt.ID,
			OptionText: opt.OptionText,
			OrderIndex: opt.OrderIndex,
		}
	}
	return PublicQuestion{
		ID:           q.ID,
		QuestionText: q.QuestionText,
		QuestionType: q.QuestionType,
		TimeLimitSec: q.TimeLimitSec,
		Points:       q.Points,
		OrderIndex:   q.OrderIndex,
		Options:      opts,
	}
}

func toModelQA(item *qaState) models.QAQuestion {
	return models.QAQuestion{
		ID:              item.ID,
		SessionID:       item.SessionID,
		StudentID:       item.StudentID,
		StudentNickname: item.StudentNickname,
		Content:         item.Content,
		Upvotes:         item.Upvotes,
		IsAnswered:      item.IsAnswered,
		CreatedAt:       item.CreatedAt,
	}
}

func copyIntMap(src map[string]int) map[string]int {
	dst := make(map[string]int, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
