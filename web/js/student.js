import { api, getToken } from './api.js';
import { downloadReviewReport, printReviewReport } from './review-export.js';

const CLIENT_ID_KEY = 'classroom_student_client_id';
const SESSION_KEY = 'classroom_student_session';

function createClientID() {
  if (window.crypto && typeof window.crypto.randomUUID === 'function') {
    return window.crypto.randomUUID();
  }
  return 'stu-' + Math.random().toString(36).slice(2, 11) + '-' + Date.now().toString(36);
}

function getOrCreateClientID() {
  let id = sessionStorage.getItem(CLIENT_ID_KEY);
  if (!id) {
    id = createClientID();
    sessionStorage.setItem(CLIENT_ID_KEY, id);
  }
  return id;
}

function readSavedSession() {
  try {
    const raw = sessionStorage.getItem(SESSION_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object') return null;
    return parsed;
  } catch (_) {
    sessionStorage.removeItem(SESSION_KEY);
    return null;
  }
}

function saveReconnectSession(pin, nickname, participantId) {
  sessionStorage.setItem(CLIENT_ID_KEY, participantId);
  sessionStorage.setItem(
    SESSION_KEY,
    JSON.stringify({
      pin,
      participantId,
      reconnectToken: participantId,
      nickname,
    })
  );
}

function escapeHTML(str) {
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

document.addEventListener('DOMContentLoaded', async () => {
  const el = {
    joinScreen: document.getElementById('join-screen'),
    joinError: document.getElementById('join-error'),
    joinForm: document.getElementById('join-form'),
    joinPin: document.getElementById('join-pin'),
    joinNickname: document.getElementById('join-nickname'),
    joinSubmitBtn: document.getElementById('join-submit-btn'),
    joinPortalLink: document.getElementById('join-portal-link'),
    joinDashboardLink: document.getElementById('join-dashboard-link'),

    playScreen: document.getElementById('play-screen'),
    connDot: document.getElementById('stu-conn-dot'),
    headerNick: document.getElementById('stu-header-nick'),
    headerPin: document.getElementById('stu-header-pin'),
    quizTitle: document.getElementById('stu-quiz-title'),
    scorePill: document.getElementById('stu-score-pill'),
    headerDashboardLink: document.getElementById('stu-header-dashboard'),
    leaveBtn: document.getElementById('stu-leave-btn'),
    leaveDialog: document.getElementById('stu-leave-dialog'),
    leaveCancelBtn: document.getElementById('stu-leave-cancel'),
    leaveConfirmBtn: document.getElementById('stu-leave-confirm'),
    errorBanner: document.getElementById('stu-error'),

    tabQuizBtn: document.getElementById('stu-tab-quiz'),
    tabQABtn: document.getElementById('stu-tab-qa'),
    qaBadge: document.getElementById('stu-qa-badge'),
    quizPanel: document.getElementById('stu-quiz-panel'),
    qaPanel: document.getElementById('stu-qa-panel'),

    lobby: document.getElementById('stu-lobby'),
    lobbyNick: document.getElementById('stu-lobby-nick'),
    lobbyPin: document.getElementById('stu-lobby-pin'),
    lobbyCount: document.getElementById('stu-lobby-count'),

    questionBox: document.getElementById('stu-question'),
    qProgress: document.getElementById('stu-q-progress'),
    timerText: document.getElementById('stu-timer-text'),
    timerBar: document.getElementById('stu-timer-bar'),
    questionText: document.getElementById('stu-question-text'),
    ackBanner: document.getElementById('stu-ack-banner'),
    resultBanner: document.getElementById('stu-result-banner'),
    scoreRankCard: document.getElementById('stu-score-rank-card'),
    optionsWrap: document.getElementById('stu-options'),
    answerSubmitBtn: document.getElementById('stu-answer-submit'),

    completedBox: document.getElementById('stu-completed'),
    finalScore: document.getElementById('stu-final-score'),
    finalRank: document.getElementById('stu-final-rank'),
    finalLeaderboard: document.getElementById('stu-final-leaderboard'),
    reviewLocked: document.getElementById('stu-review-locked'),
    answerReview: document.getElementById('stu-answer-review'),
    reviewExportActions: document.getElementById('stu-review-export-actions'),
    reviewDownloadBtn: document.getElementById('stu-review-download'),
    reviewPrintBtn: document.getElementById('stu-review-print'),
    completedDashboardBtn: document.getElementById('stu-completed-dashboard-btn'),

    qaForm: document.getElementById('stu-qa-form'),
    qaInput: document.getElementById('stu-qa-input'),
    qaCharCount: document.getElementById('stu-qa-char-count'),
    qaSubmitBtn: document.getElementById('stu-qa-submit-btn'),
    qaList: document.getElementById('stu-qa-list'),
  };

  let ws = null;
  let myClientID = getOrCreateClientID();
  let authToken = getToken();
  let authRole = '';
  let currentPin = '';
  let currentNickname = '';
  let activeTab = 'quiz';
  let intentionalLeave = false;
  let duplicateRejected = false;
  let reconnectTimer = null;
  let reconnectAttempts = 0;
  let isReconnecting = false;
  let autoSubmitAttempted = false;
  let timerDeadline = null;
  let reviewFetchInFlight = false;
  let reviewedSessionID = '';

  let state = {
    sessionId: '',
    status: 'LOBBY',
    quizTitle: 'Live Classroom',
    currentQuestionIndex: -1,
    totalQuestions: 0,
    participantCount: 1,
    remainingSec: 0,
    totalSec: 30,
    currentQuestion: null,
    questionResponseCount: 0,
    answersRevealed: false,
    hasAnswered: false,
    hasSubmitted: false,
    selectedOptionIndex: null,
    selectedOptionID: '',
    ackResponseMS: null,
    correctOptionID: '',
    myScore: 0,
    myLastPoints: 0,
    myRank: null,
    leaderboard: [],
    qaItems: [],
  };

  function showJoinError(msg) {
    if (!msg) {
      el.joinError.classList.add('hidden');
      el.joinError.textContent = '';
      return;
    }
    el.joinError.textContent = msg;
    el.joinError.classList.remove('hidden');
  }

  function showPlayError(msg) {
    if (!msg) {
      el.errorBanner.classList.add('hidden');
      el.errorBanner.textContent = '';
      return;
    }
    el.errorBanner.textContent = msg;
    el.errorBanner.classList.remove('hidden');
  }

  function setConnStatus(connected) {
    el.connDot.className = connected
      ? 'w-2.5 h-2.5 rounded-full ui-dot-live shrink-0'
      : 'w-2.5 h-2.5 rounded-full ui-dot-warn shrink-0';
  }

  function switchTab(tab) {
    activeTab = tab;
    if (tab === 'quiz') {
      el.quizPanel.classList.remove('hidden');
      el.qaPanel.classList.add('hidden');
      el.tabQuizBtn.className = 'py-2 text-xs ui-tab-active cursor-pointer';
      el.tabQABtn.className = 'py-2 text-xs ui-tab-idle cursor-pointer';
    } else {
      el.quizPanel.classList.add('hidden');
      el.qaPanel.classList.remove('hidden');
      el.tabQABtn.className = 'py-2 text-xs ui-tab-active cursor-pointer';
      el.tabQuizBtn.className = 'py-2 text-xs ui-tab-idle cursor-pointer';
    }
  }

  function sendWS(type, payload) {
    if (!ws || ws.readyState !== WebSocket.OPEN) {
      showPlayError('Connection lost. Please wait or rejoin.');
      return false;
    }
    ws.send(JSON.stringify(payload !== undefined ? { type, payload } : { type }));
    return true;
  }

  function findMyLeaderboardEntry(entries) {
    if (!Array.isArray(entries)) return null;
    return entries.find((e) => e.client_id === myClientID) || null;
  }

  function updateTimerUI() {
    const total = Math.max(1, state.totalSec || 30);
    const rem = timerDeadline !== null && state.status === 'QUESTION_ACTIVE'
      ? Math.max(0, Math.ceil((timerDeadline - Date.now()) / 1000))
      : Math.max(0, state.remainingSec || 0);
    state.remainingSec = rem;
    const pct = Math.min(100, Math.max(0, (rem / total) * 100));

    el.timerText.textContent = `${rem}s`;
    el.timerBar.style.width = `${pct}%`;

    el.timerBar.classList.remove('ui-timer-fill', 'ui-timer-fill-danger');
    if (rem <= 5 && state.status === 'QUESTION_ACTIVE') {
      el.timerBar.classList.add('ui-timer-fill-danger');
    } else {
      el.timerBar.classList.add('ui-timer-fill');
    }
  }

  function renderOptions() {
    const q = state.currentQuestion;
    el.optionsWrap.innerHTML = '';
    if (!q || !q.options) return;

    const isReveal = state.status === 'QUESTION_CLOSED';
    const isLocked = state.hasAnswered || state.hasSubmitted || isReveal;

    q.options.forEach((opt, idx) => {
      const letter = String.fromCharCode(65 + idx);
      const isSelected = opt.id === state.selectedOptionID && (!isReveal || state.hasSubmitted || state.hasAnswered);
      const isCorrect = Boolean(state.correctOptionID) && opt.id === state.correctOptionID;

      let cardStyle = 'ui-option-card';
      let badgeStyle = 'ui-option-key';
      let statusLabel = '';

      if (isReveal) {
        if (isCorrect) {
          cardStyle = 'ui-option-card-correct';
          badgeStyle = 'ui-option-key-correct';
          statusLabel = 'Correct';
        } else if (isSelected && state.correctOptionID) {
          cardStyle = 'ui-option-card-wrong';
          badgeStyle = 'ui-option-key-wrong';
          statusLabel = 'Wrong';
        } else if (isSelected) {
          cardStyle = 'ui-option-card-selected';
          badgeStyle = 'ui-option-key-selected';
          statusLabel = 'Locked';
        } else {
          cardStyle = 'ui-option-card-muted';
        }
      } else if (isSelected) {
        cardStyle = 'ui-option-card-selected';
        badgeStyle = 'ui-option-key-selected';
        statusLabel = 'Selected';
      } else if (isLocked) {
        cardStyle = 'ui-option-card-muted';
      }

      const btn = document.createElement('button');
      btn.type = 'button';
      btn.disabled = isLocked;
      btn.className = `w-full min-h-[3.75rem] flex items-center justify-between gap-3 p-3.5 text-left ${cardStyle} ${isLocked ? 'cursor-default' : 'cursor-pointer active:scale-[0.99]'}`;

      const left = document.createElement('div');
      left.className = 'flex items-center gap-3 min-w-0';

      const letterEl = document.createElement('span');
      letterEl.className = `w-8 h-8 flex items-center justify-center font-black text-sm tabular-nums shrink-0 ${badgeStyle}`;
      letterEl.textContent = letter;
      left.appendChild(letterEl);

      const textEl = document.createElement('span');
      textEl.className = 'text-base font-semibold leading-snug break-words';
      textEl.textContent = opt.option_text;
      left.appendChild(textEl);

      btn.appendChild(left);

      if (statusLabel) {
        const iconEl = document.createElement('span');
        iconEl.className = 'text-xs font-bold uppercase tracking-wider shrink-0 ui-text-secondary';
        iconEl.textContent = statusLabel;
        btn.appendChild(iconEl);
      }

      if (!isLocked) {
        btn.addEventListener('click', () => {
          if (state.hasAnswered || state.hasSubmitted || state.status !== 'QUESTION_ACTIVE') return;
          state.selectedOptionIndex = idx;
          state.selectedOptionID = opt.id;
          renderView();
        });
      }

      el.optionsWrap.appendChild(btn);
    });

    el.answerSubmitBtn.classList.toggle('hidden', state.status !== 'QUESTION_ACTIVE');
    el.answerSubmitBtn.disabled = state.selectedOptionIndex === null || state.hasSubmitted || state.hasAnswered;
    if (state.hasSubmitted || state.hasAnswered) {
      el.answerSubmitBtn.textContent = 'Answer Submitted';
      el.answerSubmitBtn.className = 'w-full min-h-12 px-4 py-3 text-base font-bold ui-btn-success-soft cursor-default';
    } else if (state.selectedOptionIndex !== null) {
      el.answerSubmitBtn.textContent = 'Submit Answer';
      el.answerSubmitBtn.className = 'w-full min-h-12 px-4 py-3 text-base ui-btn-primary cursor-pointer';
    } else {
      el.answerSubmitBtn.textContent = 'Select an answer';
      el.answerSubmitBtn.className = 'w-full min-h-12 px-4 py-3 text-base ui-btn-primary';
    }
  }

  function submitSelectedAnswer() {
    const q = state.currentQuestion;
    const selected = q && q.options && q.options[state.selectedOptionIndex];
    if (!selected || state.status !== 'QUESTION_ACTIVE' || state.hasSubmitted || state.hasAnswered) return false;
    if (!sendWS('SUBMIT_ANSWER', { question_id: q.id, option_id: selected.id })) return false;
    state.hasSubmitted = true;
    state.selectedOptionID = selected.id;
    state.ackResponseMS = null;
    renderView();
    return true;
  }

  function renderLeaderboard(targetEl, entries, limit = 5) {
    if (!entries || entries.length === 0) {
      targetEl.innerHTML = '<div class="text-sm ui-text-secondary text-center py-2">No scores recorded.</div>';
      return;
    }

    targetEl.innerHTML = entries
      .slice(0, limit)
      .map((entry, idx) => {
        const isMe = entry.client_id === myClientID;
        const rankCls = idx < 3 ? 'ui-rank-top' : 'ui-rank-other';
        const rowCls = isMe ? 'ui-option-card-selected' : 'ui-panel';
        return `<div class="flex items-center justify-between px-4 py-2.5 ${rowCls}">
          <div class="flex items-center gap-2.5 min-w-0">
            <span class="w-8 text-left font-bold tabular-nums shrink-0 ${rankCls}">#${entry.rank}</span>
            <span class="text-sm font-semibold ui-text-primary truncate">${escapeHTML(entry.nickname)}${isMe ? ' (You)' : ''}</span>
          </div>
          <div class="text-sm font-extrabold ui-text-accent tabular-nums shrink-0">${entry.score} pts</div>
        </div>`;
      })
      .join('');
  }

  function renderAnswerReview(targetEl, review) {
    targetEl.innerHTML = '';
    review.questions.forEach((question, questionIndex) => {
      const card = document.createElement('article');
      card.className = 'ui-well p-4 space-y-3';

      const title = document.createElement('h3');
      title.className = 'text-sm font-bold ui-text-primary leading-relaxed';
      title.textContent = `${questionIndex + 1}. ${question.text}`;
      card.appendChild(title);

      const options = document.createElement('div');
      options.className = 'space-y-2';
      question.options.forEach((option, optionIndex) => {
        const isCorrect = optionIndex === question.correct_index;
        const isSelected = question.selected_option === optionIndex;
        const row = document.createElement('div');
        row.className = `flex items-start justify-between gap-3 px-3 py-2.5 text-sm ${
          isCorrect
            ? 'ui-option-card-correct'
            : isSelected
              ? 'ui-option-card-wrong'
              : 'ui-panel ui-text-secondary'
        }`;

        const label = document.createElement('span');
        label.className = 'min-w-0 break-words';
        label.textContent = `${String.fromCharCode(65 + optionIndex)}. ${option.text}`;
        row.appendChild(label);

        const detail = document.createElement('span');
        detail.className = 'shrink-0 text-right text-xs font-semibold tabular-nums';
        const tags = [];
        if (isCorrect) tags.push('Correct');
        if (isSelected) tags.push('Your answer');
        tags.push(`${option.count} picked`);
        detail.textContent = tags.join(' · ');
        row.appendChild(detail);
        options.appendChild(row);
      });
      card.appendChild(options);

      const outcome = document.createElement('p');
      outcome.className = 'text-xs font-semibold ui-text-secondary tabular-nums';
      outcome.textContent = question.selected_option === null
        ? 'No answer submitted'
        : `${question.is_correct ? 'Correct' : 'Incorrect'} · ${question.points_earned} points earned`;
      card.appendChild(outcome);
      targetEl.appendChild(card);
    });
  }

  async function loadAnswerReview() {
    if (!state.sessionId || !state.answersRevealed || reviewFetchInFlight || reviewedSessionID === state.sessionId) return;
    reviewFetchInFlight = true;
    const sessionID = state.sessionId;
    try {
      const params = authToken ? {} : { participant_id: myClientID };
      const review = await api.getSessionReview(sessionID, params);
      if (!review.answers_revealed) throw new Error('Answers have not been revealed by the instructor yet.');
      renderAnswerReview(el.answerReview, review);
      el.reviewLocked.classList.add('hidden');
      el.answerReview.classList.remove('hidden');
      el.reviewExportActions.classList.remove('hidden');
      const meta = {
        quizTitle: review.quiz_title || state.quizTitle,
        studentName: currentNickname,
        score: state.myScore,
        rank: state.myRank,
      };
      el.reviewDownloadBtn.onclick = () => downloadReviewReport(review, meta);
      el.reviewPrintBtn.onclick = () => printReviewReport(review, meta);
      reviewedSessionID = sessionID;
    } catch (err) {
      el.reviewExportActions.classList.add('hidden');
      showPlayError(err.message || 'Unable to load answer review.');
    } finally {
      reviewFetchInFlight = false;
    }
  }

  function renderQA() {
    const items = state.qaItems || [];
    el.qaBadge.textContent = String(items.length);

    if (items.length === 0) {
      el.qaList.innerHTML = '<div class="text-sm ui-text-secondary text-center py-8 ui-dashed">No questions posted yet. Be the first to ask!</div>';
      return;
    }

    el.qaList.innerHTML = '';
    items.forEach((item) => {
      const hasUpvoted = Array.isArray(item.upvoter_ids) && item.upvoter_ids.includes(myClientID);

      const card = document.createElement('div');
      card.className = `p-4 space-y-2.5 ${
        item.is_answered ? 'ui-well opacity-80' : 'ui-card'
      }`;

      const top = document.createElement('div');
      top.className = 'flex items-center justify-between gap-2';

      const authorWrap = document.createElement('div');
      authorWrap.className = 'flex items-center gap-2 min-w-0';
      const author = document.createElement('span');
      author.className = 'text-xs font-bold ui-text-accent truncate';
      author.textContent = item.student_nickname || 'Student';
      authorWrap.appendChild(author);

      if (item.is_answered) {
        const ansPill = document.createElement('span');
        ansPill.className = 'px-2 py-0.5 text-[11px] font-bold ui-badge-success';
        ansPill.textContent = 'Answered';
        authorWrap.appendChild(ansPill);
      }
      top.appendChild(authorWrap);

      const upvoteBtn = document.createElement('button');
      upvoteBtn.type = 'button';
      upvoteBtn.className = hasUpvoted
        ? 'inline-flex items-center gap-1.5 px-3 py-1 text-xs tabular-nums ui-btn-primary cursor-pointer'
        : 'inline-flex items-center gap-1.5 px-3 py-1 text-xs font-bold tabular-nums ui-btn-secondary cursor-pointer';
      upvoteBtn.textContent = `▲ ${item.upvotes}`;
      upvoteBtn.addEventListener('click', () => {
        sendWS('QA_UPVOTE', { qa_id: item.id });
      });
      top.appendChild(upvoteBtn);

      card.appendChild(top);

      const body = document.createElement('p');
      body.className = 'text-sm ui-text-primary leading-relaxed break-words';
      body.textContent = item.content;
      card.appendChild(body);

      el.qaList.appendChild(card);
    });
  }

  function renderView() {
    el.headerNick.textContent = currentNickname;
    el.headerPin.textContent = currentPin;
    el.quizTitle.textContent = state.quizTitle || 'Live Classroom';
    el.scorePill.textContent = `${state.myScore} pts`;

    el.lobby.classList.add('hidden');
    el.questionBox.classList.add('hidden');
    el.completedBox.classList.add('hidden');

    if (state.status === 'LOBBY') {
      el.lobby.classList.remove('hidden');
      el.lobbyNick.textContent = currentNickname;
      el.lobbyPin.textContent = currentPin;
      el.lobbyCount.textContent = String(state.participantCount);
    } else if (state.status === 'QUESTION_ACTIVE' || state.status === 'QUESTION_CLOSED') {
      el.questionBox.classList.remove('hidden');
      const q = state.currentQuestion;
      el.qProgress.textContent = `Question ${state.currentQuestionIndex + 1} of ${state.totalQuestions}`;
      el.questionText.textContent = q ? q.question_text : '';

      updateTimerUI();

      if (state.status === 'QUESTION_ACTIVE') {
        el.resultBanner.classList.add('hidden');
        el.scoreRankCard.classList.add('hidden');
        if (state.hasAnswered || state.hasSubmitted) {
          el.ackBanner.textContent = 'Answer locked in — waiting for next question';
          el.ackBanner.classList.remove('hidden');
        } else {
          el.ackBanner.classList.add('hidden');
        }
      } else {
        el.ackBanner.classList.add('hidden');
        el.resultBanner.classList.add('hidden');
        el.scoreRankCard.classList.add('hidden');
        el.ackBanner.textContent = `Time's up — waiting for host. ${state.questionResponseCount} responses received.`;
        el.ackBanner.classList.remove('hidden');
      }

      renderOptions();
    } else if (state.status === 'COMPLETED') {
      el.completedBox.classList.remove('hidden');
      el.completedDashboardBtn.classList.toggle('hidden', authRole !== 'student');
      el.reviewExportActions.classList.toggle('hidden', !state.answersRevealed);
      el.finalScore.textContent = String(state.myScore);
      el.finalRank.textContent = state.myRank ? `#${state.myRank}` : '-';
      renderLeaderboard(el.finalLeaderboard, state.leaderboard, 5);
      el.reviewLocked.classList.toggle('hidden', state.answersRevealed);
      el.answerReview.classList.toggle('hidden', !state.answersRevealed);
      if (state.answersRevealed) loadAnswerReview();
    }

    renderQA();
  }

  function handleMessage(env) {
    const p = env.payload || {};
    switch (env.type) {
      case 'ROOM_STATE': {
        const previousSessionID = state.sessionId;
        if (p.client_id) {
          myClientID = p.client_id;
        }
        reconnectAttempts = 0;
        isReconnecting = false;
        showPlayError('');
        saveReconnectSession(currentPin, currentNickname, myClientID);

        state.sessionId = p.session_id || state.sessionId;
        if (previousSessionID && state.sessionId !== previousSessionID) {
          reviewedSessionID = '';
        }
        state.status = p.status || 'LOBBY';
        state.answersRevealed = Boolean(p.answers_revealed);
        state.quizTitle = p.quiz_title || 'Live Classroom';
        state.currentQuestionIndex = p.current_question_index ?? -1;
        state.totalQuestions = p.total_questions || 0;
        state.participantCount = p.participant_count || 1;
        state.remainingSec = p.remaining_sec || 0;
        state.currentQuestion = p.current_question || null;
        state.totalSec = p.current_question ? p.current_question.time_limit_sec : 30;
        const tallySum = p.tallies
          ? Object.values(p.tallies).reduce((acc, v) => acc + (Number(v) || 0), 0)
          : 0;
        state.questionResponseCount = tallySum;
        timerDeadline = state.status === 'QUESTION_ACTIVE'
          ? Date.now() + state.remainingSec * 1000 - 250
          : null;
        state.hasAnswered = Boolean(p.has_answered);
        state.hasSubmitted = Boolean(p.has_answered);
        state.selectedOptionID = p.selected_option_id || '';
        state.selectedOptionIndex = state.currentQuestion && state.selectedOptionID
          ? state.currentQuestion.options.findIndex((option) => option.id === state.selectedOptionID)
          : null;
        if (state.selectedOptionIndex < 0) state.selectedOptionIndex = null;
        state.correctOptionID = p.correct_option_id || '';
        state.myScore = p.my_score || 0;
        state.myLastPoints = p.my_last_points || 0;
        state.leaderboard = p.leaderboard || [];
        const me = findMyLeaderboardEntry(state.leaderboard);
        state.myRank = me ? me.rank : null;
        if (me) state.myScore = me.score;
        state.qaItems = p.qa_items || [];
        renderView();
        break;
      }

      case 'PARTICIPANT_UPDATE':
        state.participantCount = p.participant_count || 0;
        if (state.status === 'LOBBY') {
          el.lobbyCount.textContent = String(state.participantCount);
        }
        break;

      case 'QUESTION_STARTED':
        showPlayError('');
        state.status = 'QUESTION_ACTIVE';
        state.currentQuestionIndex = p.question_index ?? 0;
        state.totalQuestions = p.total_questions || state.totalQuestions;
        state.currentQuestion = p.question;
        state.remainingSec = p.remaining_sec || (p.question ? p.question.time_limit_sec : 30);
        state.totalSec = p.question ? p.question.time_limit_sec : 30;
        state.hasAnswered = false;
        state.hasSubmitted = false;
        autoSubmitAttempted = false;
        state.questionResponseCount = 0;
        state.selectedOptionIndex = null;
        state.selectedOptionID = '';
        state.ackResponseMS = null;
        timerDeadline = Date.now() + Math.max(1, state.remainingSec) * 1000 - 250;
        state.correctOptionID = '';
        state.myLastPoints = 0;
        switchTab('quiz');
        renderView();
        break;

      case 'TIMER_TICK':
        state.remainingSec = p.remaining_sec ?? 0;
        state.totalSec = p.total_sec || state.totalSec;
        timerDeadline = Date.now() + state.remainingSec * 1000 - 250;
        if (state.remainingSec === 0 && state.selectedOptionIndex !== null && !state.hasSubmitted && !autoSubmitAttempted) {
          autoSubmitAttempted = true;
          submitSelectedAnswer();
        }
        updateTimerUI();
        break;

      case 'ANSWER_ACK':
        state.hasAnswered = true;
        state.hasSubmitted = true;
        state.selectedOptionID = p.option_id || state.selectedOptionID;
        if (state.currentQuestion && state.currentQuestion.options) {
          const index = state.currentQuestion.options.findIndex((option) => option.id === state.selectedOptionID);
          state.selectedOptionIndex = index >= 0 ? index : state.selectedOptionIndex;
        }
        state.ackResponseMS = typeof p.response_time_ms === 'number' ? p.response_time_ms : null;
        renderView();
        break;

      case 'QUESTION_CLOSED':
      case 'QUESTION_RESULT': {
        state.status = 'QUESTION_CLOSED';
        timerDeadline = null;
        state.remainingSec = 0;
        state.questionResponseCount = p.total_responses || 0;
        state.correctOptionID = '';
        state.tallies = p.tallies || state.tallies;
        renderView();
        break;
      }

      case 'QA_UPDATE':
        state.qaItems = p.items || [];
        renderQA();
        break;

      case 'SESSION_END': {
        state.sessionId = p.session_id || state.sessionId;
        state.status = 'COMPLETED';
        state.answersRevealed = Boolean(p.answers_revealed);
        timerDeadline = null;
        state.leaderboard = p.leaderboard || [];
        state.qaItems = p.qa_items || state.qaItems;
        const me = findMyLeaderboardEntry(state.leaderboard);
        if (me) {
          state.myScore = me.score;
          state.myRank = me.rank;
        }
        switchTab('quiz');
        renderView();
        break;
      }

      case 'ANSWERS_REVEALED':
        if (p.session_id && p.session_id !== state.sessionId) break;
        state.answersRevealed = Boolean(p.answers_revealed);
        reviewedSessionID = '';
        renderView();
        if (state.answersRevealed) loadAnswerReview();
        break;

      case 'ERROR':
        if (p.code === 'DUPLICATE_NICKNAME') {
          duplicateRejected = true;
          clearReconnectTimer();
          clearStoredSession(true);
          if (ws) {
            ws.onclose = null;
            ws.close(1000, 'Duplicate nickname');
            ws = null;
          }
          el.playScreen.classList.add('hidden');
          el.joinScreen.classList.remove('hidden');
          showJoinError(p.message || 'That nickname is already taken in this session. Please choose another.');
          el.joinNickname.focus();
          break;
        }
        showPlayError(p.message || 'Action rejected by server.');
        break;
    }
  }

  function clearReconnectTimer() {
    if (reconnectTimer !== null) {
      window.clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function clearStoredSession(rotateToken = false) {
    sessionStorage.removeItem(SESSION_KEY);
    if (rotateToken) {
      myClientID = createClientID();
      sessionStorage.setItem(CLIENT_ID_KEY, myClientID);
    } else {
      sessionStorage.removeItem(CLIENT_ID_KEY);
    }
  }

  function scheduleReconnect() {
    if (intentionalLeave || duplicateRejected || !currentPin || !currentNickname) return;
    if (reconnectTimer !== null) return;
    const delay = Math.min(8000, 1000 * Math.pow(2, reconnectAttempts));
    reconnectAttempts += 1;
    showPlayError('Connection lost. Reconnecting automatically...');
    reconnectTimer = window.setTimeout(() => {
      reconnectTimer = null;
      attemptReconnect();
    }, delay);
  }

  async function attemptReconnect() {
    if (intentionalLeave || duplicateRejected || !currentPin || !currentNickname) return;
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
    if (isReconnecting) return;
    isReconnecting = true;
    try {
      await joinRoom(currentPin, currentNickname, { isReconnect: true });
    } catch (err) {
      isReconnecting = false;
      if (err && err.sessionMissing) {
        clearStoredSession(true);
        el.playScreen.classList.add('hidden');
        el.joinScreen.classList.remove('hidden');
        showJoinError(err.message || 'Session is no longer active.');
        return;
      }
      scheduleReconnect();
    }
  }

  async function joinRoom(pin, nickname, { isReconnect = false } = {}) {
    if (!isReconnect) {
      showJoinError('');
    }
    el.joinSubmitBtn.disabled = true;
    el.joinSubmitBtn.textContent = 'Connecting...';
    clearReconnectTimer();
    duplicateRejected = false;
    intentionalLeave = false;

    const existing = readSavedSession();
    if (existing && existing.pin && existing.pin !== pin) {
      clearStoredSession(true);
    } else if (existing && existing.pin === pin && (existing.reconnectToken || existing.participantId)) {
      myClientID = existing.reconnectToken || existing.participantId;
      sessionStorage.setItem(CLIENT_ID_KEY, myClientID);
    }

    try {
      const res = await fetch(`/api/sessions/${encodeURIComponent(pin)}`);
      const data = await res.json();
      if (!res.ok) {
        if (res.status === 404) {
          clearStoredSession(true);
        }
        const err = new Error(data.error || 'Session not found. Check your 6-digit PIN.');
        err.sessionMissing = res.status === 404;
        throw err;
      }

      currentPin = pin;
      currentNickname = nickname;
      saveReconnectSession(pin, nickname, myClientID);

      const url = new URL(window.location.href);
      url.searchParams.set('pin', pin);
      window.history.replaceState({}, '', url.toString());

      el.joinScreen.classList.add('hidden');
      el.playScreen.classList.remove('hidden');
      if (!isReconnect) {
        showPlayError('');
        switchTab('quiz');
      }

      if (ws) {
        ws.onclose = null;
        ws.onerror = null;
        ws.close();
        ws = null;
      }

      const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      let wsURL = `${proto}//${window.location.host}/ws/sessions/${encodeURIComponent(pin)}?role=student&nickname=${encodeURIComponent(nickname)}&client_id=${encodeURIComponent(myClientID)}&reconnect_token=${encodeURIComponent(myClientID)}`;
      if (authToken) {
        wsURL += `&token=${encodeURIComponent(authToken)}`;
      }

      setConnStatus(false);
      ws = new WebSocket(wsURL);
      ws.onopen = () => {
        setConnStatus(true);
        isReconnecting = false;
        reconnectAttempts = 0;
        showPlayError('');
      };
      ws.onclose = () => {
        setConnStatus(false);
        isReconnecting = false;
        if (!intentionalLeave && !duplicateRejected) {
          scheduleReconnect();
        }
      };
      ws.onerror = () => {
        setConnStatus(false);
      };
      ws.onmessage = (event) => {
        try {
          handleMessage(JSON.parse(event.data));
        } catch (_) {
          // Ignore malformed JSON
        }
      };
    } catch (err) {
      isReconnecting = false;
      if (!isReconnect) {
        showJoinError(err.message || 'Unable to join session.');
      } else {
        throw err;
      }
    } finally {
      el.joinSubmitBtn.disabled = false;
      el.joinSubmitBtn.textContent = 'Enter Classroom →';
    }
  }

  el.joinForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    const pin = el.joinPin.value.trim();
    const nickname = el.joinNickname.value.trim();
    if (!/^\d{6}$/.test(pin)) {
      showJoinError('Please enter a valid 6-digit PIN.');
      return;
    }
    if (!nickname) {
      showJoinError('Please enter your nickname or student ID.');
      return;
    }
    await joinRoom(pin, nickname);
  });

  el.joinPin.addEventListener('input', () => {
    el.joinPin.value = el.joinPin.value.replace(/\D/g, '').slice(0, 6);
  });

  el.answerSubmitBtn.addEventListener('click', submitSelectedAnswer);

  window.setInterval(() => {
    if (state.status !== 'QUESTION_ACTIVE' || timerDeadline === null) return;
    if (timerDeadline - Date.now() <= 0 && state.selectedOptionIndex !== null && !state.hasSubmitted && !autoSubmitAttempted) {
      autoSubmitAttempted = true;
      submitSelectedAnswer();
    }
    updateTimerUI();
  }, 100);

  el.leaveBtn.addEventListener('click', () => {
    el.leaveDialog.classList.remove('hidden');
    el.leaveCancelBtn.focus();
  });

  el.leaveCancelBtn.addEventListener('click', () => {
    el.leaveDialog.classList.add('hidden');
    el.leaveBtn.focus();
  });

  el.leaveConfirmBtn.addEventListener('click', () => {
    intentionalLeave = true;
    clearReconnectTimer();
    timerDeadline = null;
    if (ws && ws.readyState === WebSocket.OPEN) {
      sendWS('LEAVE_SESSION');
      ws.close(1000, 'Student left quiz');
    } else if (ws) {
      ws.close(1000, 'Student left quiz');
    }
    ws = null;
    clearStoredSession(false);
    window.location.replace(authRole === 'student' ? '/student' : '/join');
  });

  window.addEventListener('online', () => {
    if (!el.playScreen.classList.contains('hidden')) {
      clearReconnectTimer();
      attemptReconnect();
    }
  });

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && !el.playScreen.classList.contains('hidden')) {
      if (!ws || ws.readyState === WebSocket.CLOSED) {
        clearReconnectTimer();
        attemptReconnect();
      }
    }
  });

  el.tabQuizBtn.addEventListener('click', () => switchTab('quiz'));
  el.tabQABtn.addEventListener('click', () => switchTab('qa'));

  el.qaInput.addEventListener('input', () => {
    el.qaCharCount.textContent = `${el.qaInput.value.length} / 280`;
  });

  el.qaForm.addEventListener('submit', (e) => {
    e.preventDefault();
    const content = el.qaInput.value.trim();
    if (!content) return;
    if (content.length > 280) {
      showPlayError('Question must be 280 characters or fewer.');
      return;
    }
    if (sendWS('QA_SUBMIT', { content })) {
      el.qaInput.value = '';
      el.qaCharCount.textContent = '0 / 280';
      showPlayError('');
    }
  });

  // Check optional logged-in student to pre-fill the nickname and show a dashboard return path.
  if (authToken) {
    try {
      const me = await api.me();
      authRole = me && me.role === 'student' ? 'student' : '';
      if (authRole === 'student') {
        if (me.name && !el.joinNickname.value.trim()) el.joinNickname.value = me.name;
        el.joinDashboardLink.classList.remove('hidden');
        el.headerDashboardLink.classList.remove('hidden');
        if (el.joinPortalLink) {
          el.joinPortalLink.href = '/';
          el.joinPortalLink.textContent = `Signed in as ${me.name} • Student Dashboard →`;
        }
      }
    } catch (_) {
      authToken = '';
      authRole = '';
    }
  }

  // Read ?pin= from QR code / URL and support seamless page-refresh reconnect
  const params = new URLSearchParams(window.location.search);
  const urlPin = (params.get('pin') || '').replace(/\D/g, '').slice(0, 6);
  const autoJoin = params.get('auto') === '1';
  if (urlPin) {
    el.joinPin.value = urlPin;
  }

  let joined = false;
  const saved = readSavedSession();
  if (saved && saved.pin && saved.nickname) {
    if (urlPin && urlPin !== saved.pin) {
      clearStoredSession(true);
    } else {
      const token = saved.reconnectToken || saved.participantId;
      if (token) {
        myClientID = token;
        sessionStorage.setItem(CLIENT_ID_KEY, myClientID);
      }
      el.joinPin.value = saved.pin;
      el.joinNickname.value = saved.nickname;
      joined = true;
      await joinRoom(saved.pin, saved.nickname);
    }
  }

  if (!joined && autoJoin && /^\d{6}$/.test(urlPin) && el.joinNickname.value.trim()) {
    await joinRoom(urlPin, el.joinNickname.value.trim());
  }
});
