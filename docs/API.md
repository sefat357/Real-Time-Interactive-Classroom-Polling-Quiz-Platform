# API & WebSocket Protocol Reference

This reference documents every HTTP endpoint in [internal/api/router.go](../internal/api/router.go) and every WebSocket frame in [internal/ws/protocol.go](../internal/ws/protocol.go).

---

## REST API

All JSON errors use the standard envelope:

```json
{ "error": "human-readable message" }
```

Protected routes require `Authorization: Bearer <jwt_token>`.

### Health Checks

#### `GET /health` and `GET /api/health`
- **Auth:** Public
- **Response `200 OK`:**
  ```json
  { "status": "ok" }
  ```

---

### Authentication

#### `POST /api/auth/register`
- **Auth:** Public
- **Request JSON:**
  ```json
  {
    "name": "Prof. Alan Turing",
    "email": "alan@university.edu",
    "password": "securepassword123",
    "role": "instructor"
  }
  ```
  `role` must be `"instructor"` or `"student"`. `password` must be at least 8 characters.
- **Response `201 Created`:**
  ```json
  {
    "token": "<jwt>",
    "user": {
      "id": "uuid",
      "name": "Prof. Alan Turing",
      "email": "alan@university.edu",
      "role": "instructor",
      "created_at": "2026-12-08T00:00:00Z"
    }
  }
  ```
- **Errors:** `400 Bad Request` (validation error), `409 Conflict` (duplicate email).

#### `POST /api/auth/login`
- **Auth:** Public
- **Request JSON:**
  ```json
  {
    "email": "alan@university.edu",
    "password": "securepassword123"
  }
  ```
- **Response `200 OK`:** Same `AuthResponse` JSON as `/api/auth/register`.
- **Errors:** `400 Bad Request`, `401 Unauthorized`.

#### `GET /api/auth/me`
- **Auth:** Required (any valid JWT)
- **Response `200 OK`:** `UserResponse` object (`id`, `name`, `email`, `role`, `created_at`).
- **Errors:** `401 Unauthorized`, `404 Not Found`.

---

### Quizzes (Instructor Only)

All `/api/quizzes*` endpoints require a valid JWT with `role = "instructor"`. Student tokens receive `403 Forbidden`.

#### `POST /api/quizzes`
- **Auth:** Instructor
- **Request JSON:**
  ```json
  {
    "title": "Go Concurrency Check",
    "description": "Optional summary",
    "questions": [
      {
        "question_text": "Which primitive serializes room state?",
        "question_type": "MULTIPLE_CHOICE",
        "time_limit_sec": 15,
        "points": 1000,
        "options": [
          { "option_text": "Single room goroutine", "is_correct": true },
          { "option_text": "Global sleep", "is_correct": false }
        ]
      }
    ]
  }
  ```
  - `question_type`: `"MULTIPLE_CHOICE"` (default, requires exactly 1 `is_correct: true` option) or `"POLL"` (forces all `is_correct: false`).
  - Defaults if omitted on create: `time_limit_sec = 30`, `points = 1000`.
- **Response `201 Created`:** Full `Quiz` object including `id`, `can_edit: true`, and nested `questions`/`options`.
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`.

#### `GET /api/quizzes`
- **Auth:** Instructor
- **Response `200 OK`:** Array of `Quiz` summaries (`id`, `instructor_id`, `title`, `description`, `question_count`, `session_count`, `can_edit`, `created_at`) owned by the caller.

#### `GET /api/quizzes/{id}`
- **Auth:** Instructor (owner only)
- **Response `200 OK`:** Full `Quiz` including `questions` and `options`.
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

#### `PUT /api/quizzes/{id}`
- **Auth:** Instructor (owner only)
- **Request JSON:** Same schema as `POST /api/quizzes` (positive `time_limit_sec` and `points` required explicitly).
- **Behavior:** Only unlaunched quizzes (`session_count == 0`) may be edited in place.
- **Response `200 OK`:** Updated `Quiz` object.
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict` (quiz already launched).

#### `POST /api/quizzes/{id}/duplicate`
- **Auth:** Instructor (owner only)
- **Response `201 Created`:** Fresh editable `Quiz` copy (`session_count: 0`, `can_edit: true`, title suffixed with `" (Copy)"`).
- **Errors:** `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

#### `DELETE /api/quizzes/{id}`
- **Auth:** Instructor (owner only)
- **Response `200 OK`:** `{ "message": "quiz deleted" }`
- **Errors:** `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict` (quiz already launched).

---

### Sessions, Review & Student History

#### `POST /api/sessions`
- **Auth:** Instructor (quiz owner only)
- **Request JSON:** `{ "quiz_id": "<uuid>" }`
- **Response `201 Created`:**
  ```json
  {
    "session_id": "uuid",
    "quiz_id": "uuid",
    "pin": "123456",
    "status": "LOBBY",
    "join_url": "http://localhost:8080/join?pin=123456"
  }
  ```
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

#### `GET /api/sessions`
- **Auth:** Instructor
- **Response `200 OK`:** Array of `SessionListItem` objects (`id`, `quiz_id`, `quiz_title`, `instructor_id`, `pin`, `status`, `answers_revealed`, `started_at`, `ended_at`) owned by the instructor, overlayed with live room status if active.

#### `GET /api/sessions/{pin}`
- **Auth:** Public (used by students before opening WebSocket)
- **Response `200 OK`:**
  ```json
  {
    "session_id": "uuid",
    "quiz_title": "Go Concurrency Check",
    "pin": "123456",
    "status": "LOBBY",
    "participant_count": 12
  }
  ```
- **Errors:** `400 Bad Request`, `404 Not Found`.

#### `POST /api/sessions/{id}/reveal`
- **Auth:** Instructor (session owner only)
- **Request JSON (optional):** `{ "revealed": true }` (defaults to `true` when body is omitted).
- **Behavior:** Flushes pending async writes, updates `sessions.answers_revealed` in SQLite for completed sessions, and broadcasts `ANSWERS_REVEALED` if the live room is still in memory.
- **Response `200 OK`:** `{ "session_id": "uuid", "answers_revealed": true }`
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict` (session still in progress).

#### `GET /api/sessions/{id}/review`
- **Auth:** Optional JWT (`OptionalMiddleware`)
  - **Owning Instructor:** Always allowed once session is `COMPLETED`/`ENDED`.
  - **Authenticated Student:** Allowed if they participated in the session **and** `answers_revealed == true`.
  - **Guest Student (no JWT):** Must supply `?participant_id=<client_id>` or `?nickname=<nickname>`; allowed if matched **and** `answers_revealed == true`.
- **Response `200 OK`:** `SessionReview` (`session_id`, `quiz_title`, `status`, `answers_revealed`, `questions[]` with `correct_index`, `selected_option`, `is_correct`, `points_earned`, and per-option `count`).
- **Errors:** `400 Bad Request`, `401 Unauthorized` (malformed token), `403 Forbidden` (not owner, participant not found, or answers not revealed yet), `404 Not Found`, `409 Conflict` (session still active).

#### `GET /api/student/history`
- **Auth:** Required (any valid JWT; scoped to `claims.UserID`)
- **Response `200 OK`:** Array of `StudentSessionHistoryItem` (`session_id`, `quiz_title`, `pin`, `joined_at`, `score`, `rank`, `status`, `answers_revealed`).

---

### Reports (Instructor Only)

#### `GET /api/sessions/{id}/report/csv`
- **Auth:** Instructor (session owner only)
- **Response `200 OK`:** `text/csv; charset=utf-8` attachment (`session-<pin>-report.csv`).
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

#### `GET /api/sessions/{id}/report/pdf`
- **Auth:** Instructor (session owner only)
- **Response `200 OK`:** `application/pdf` attachment (`session-<pin>-report.pdf`).
- **Errors:** `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`.

---

### Frontend & Static Routes

- `GET /` and `GET /student` — Portal (`web/index.html`)
- `GET /join` — Student join & live quiz view (`web/join.html`)
- `GET /css/*`, `GET /js/*`, `GET /vendor/*`, `GET /static/*` — Static assets from `web/`

---

## WebSocket Protocol (`GET /ws/sessions/{pin}`)

### Connection Query Parameters

- **Host (`role=host`):**
  - `role=host`
  - `token=<jwt>` (or `Authorization: Bearer <jwt>` header). Must be valid instructor JWT matching the room owner (`room.InstructorID()`).
- **Student (`role=student`):**
  - `role=student`
  - `nickname=<string>` (required, max 64 chars)
  - `client_id=<uuid>` or `reconnect_token=<uuid>` or `participant_id=<uuid>` (optional; generated server-side if omitted; used to restore live state and reclaim nickname on reconnect)
  - `token=<jwt>` (optional; attaches authenticated `user_id` for `/api/student/history`)

### Message Envelope

All WebSocket text frames use:

```json
{
  "type": "MESSAGE_TYPE",
  "payload": {}
}
```

### Room Lifecycle State Machine

```text
LOBBY ──(START_QUESTION)──▶ QUESTION_ACTIVE ──(timer=0 or CLOSE_QUESTION)──▶ QUESTION_CLOSED
  │                              ▲                                                  │
  │                              └────────────(NEXT_QUESTION / START_QUESTION)──────┤
  │                                                                                 │
  └────────────────────────(END_SESSION or NEXT_QUESTION on last Q)─────────▶ COMPLETED
```

Note: `StatusQuestionReveal` is defined as an alias of `StatusQuestionClosed` (`"QUESTION_CLOSED"`).

### Client -> Server Messages

| Type | Role | Payload | Notes |
| --- | --- | --- | --- |
| `START_QUESTION` | Host | `{ "question_index"?: number }` | Starts question 0 (from lobby), `question_index`, or next question |
| `CLOSE_QUESTION` / `REVEAL_QUESTION` | Host | none | Closes the active question and stops its timer |
| `NEXT_QUESTION` | Host | none | Advances to next question or completes session after last question |
| `END_SESSION` | Host | none | Transitions room to `COMPLETED`, persists summary, broadcasts `SESSION_END` |
| `QA_MARK_ANSWERED` | Host | `{ "qa_id": string, "is_answered"?: boolean }` | Toggles answered state on a Q&A item (`is_answered` defaults to `true`) |
| `SUBMIT_ANSWER` | Student | `{ "question_id": string, "option_id": string }` | Accepted once per student per active question; duplicates return `ALREADY_ANSWERED` |
| `LEAVE_SESSION` | Student | none | Marks connection unregistered and closes socket |
| `QA_SUBMIT` | Any | `{ "content": string }` | 1–500 trimmed characters; broadcasts `QA_UPDATE` |
| `QA_UPVOTE` | Any | `{ "qa_id": string }` | Toggles caller's upvote and broadcasts sorted `QA_UPDATE` |

### Server -> Client Messages

| Type | Target | Payload Highlights |
| --- | --- | --- |
| `ROOM_STATE` | Connecting client | `session_id`, `quiz_id`, `quiz_title`, `pin`, `status`, `role`, `client_id`, `current_question_index`, `total_questions`, `participant_count`, `remaining_sec`, `current_question` (no `is_correct`), `tallies`, `answers_revealed`, `has_answered`, `selected_option_id`, `my_score` (only when `COMPLETED`), `correct_option_id` (only when `COMPLETED && answers_revealed`), `participants` (host only), `leaderboard` (when `COMPLETED`), `qa_items` |
| `PARTICIPANT_UPDATE` | Room | `{ "participant_count": number, "participants": ParticipantInfo[] }` |
| `QUESTION_STARTED` | Room | `{ "question_index", "total_questions", "remaining_sec", "question": PublicQuestion }` |
| `TIMER_TICK` | Room | `{ "question_id", "remaining_sec", "total_sec" }` |
| `ANSWER_ACK` | Submitter | `{ "question_id", "option_id", "accepted": true, "response_time_ms" }` |
| `TALLY_UPDATE` | Room | `{ "question_id", "tallies": { "<opt_id>": count }, "total_responses", "participant_count" }` |
| `QUESTION_CLOSED` | Room | `{ "question_id", "question_index", "total_responses", "tallies" }` |
| `QUESTION_RESULT` | Room | Schema reserved for reveal results (`question_id`, `question_index`, `correct_option_id`, `tallies`, `total_responses`, `question_scores`, `leaderboard`) |
| `QA_UPDATE` | Room | `{ "items": QAItem[] }` sorted by `upvotes DESC, created_at ASC, id ASC` |
| `SESSION_END` | Room | `{ "session_id", "pin", "answers_revealed", "leaderboard": LeaderboardEntry[], "qa_items": QAItem[] }` |
| `ANSWERS_REVEALED` | Room | `{ "session_id", "answers_revealed": boolean }` |
| `ERROR` | Sender | `{ "code": string, "message": string }` — e.g. `DUPLICATE_NICKNAME`, `ALREADY_ANSWERED`, `QUESTION_NOT_ACTIVE`, `UNAUTHORIZED`, `INVALID_PAYLOAD`, `INVALID_JSON` |
