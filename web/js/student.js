import { api, getToken } from './api.js';
import { downloadReviewReport, printReviewReport } from './review-export.js';

const CLIENT_ID_KEY = 'classroom_student_client_id';
const SESSION_KEY = 'classroom_student_session';

function getOrCreateClientID() {
  let id = sessionStorage.getItem(CLIENT_ID_KEY);
  if (!id) {
    if (window.crypto && typeof window.crypto.randomUUID === 'function') {
      id = window.crypto.randomUUID();
    } else {
      id = 'stu-' + Math.random().toString(36).slice(2, 11) + '-' + Date.now().toString(36);
    }
    sessionStorage.setItem(CLIENT_ID_KEY, id);
  }
  return id;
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
      ? 'w-2.5 h-2.5 rounded-full bg-emerald-400 shrink-0'
      : 'w-2.5 h-2.5 rounded-full bg-amber-400 shrink-0';
  }

  function switchTab(tab) {
    activeTab = tab;
    if (tab === 'quiz') {
      el.quizPanel.classList.remove('hidden');
      el.qaPanel.classList.add('hidden');
      el.tabQuizBtn.className = 'py-2 rounded-lg text-xs font-bold bg-indigo-600 text-white shadow cursor-pointer';
      el.tabQABtn.className = 'py-2 rounded-lg text-xs font-bold text-slate-300 hover:text-white cursor-pointer';
    } else {
      el.quizPanel.classList.add('hidden');
      el.qaPanel.classList.remove('hidden');
      el.tabQABtn.className = 'py-2 rounded-lg text-xs font-bold bg-indigo-600 text-white shadow cursor-pointer';
      el.tabQuizBtn.className = 'py-2 rounded-lg text-xs font-bold text-slate-300 hover:text-white cursor-pointer';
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

    el.timerBar.classList.remove('bg-emerald-400', 'bg-amber-400', 'bg-rose-500');
    if (rem <= 5 && state.status === 'QUESTION_ACTIVE') {
      el.timerBar.classList.add('bg-rose-500');
    } else if (pct <= 40 && state.status === 'QUESTION_ACTIVE') {
      el.timerBar.classList.add('bg-amber-400');
    } else {
      el.timerBar.classList.add('bg-emerald-400');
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

      let cardStyle = 'bg-slate-900 border-slate-700 hover:border-indigo-400 text-white';
      let badgeStyle = 'bg-slate-800 text-slate-200 border-slate-600';
      let statusIcon = '';

      if (isReveal) {
        if (isCorrect) {
          cardStyle = 'bg-emerald-500/20 border-emerald-400 text-emerald-100';
          badgeStyle = 'bg-emerald-500 text-slate-950 border-emerald-400';
          statusIcon = '✓';
        } else if (isSelected && state.correctOptionID) {
          cardStyle = 'bg-rose-500/20 border-rose-400 text-rose-100';
          badgeStyle = 'bg-rose-500 text-white border-rose-400';
          statusIcon = '✗';
        } else if (isSelected) {
          cardStyle = 'bg-indigo-500/20 border-indigo-400 text-indigo-100';
          badgeStyle = 'bg-indigo-500 text-white border-indigo-400';
          statusIcon = '✓';
        } else {
          cardStyle = 'bg-slate-900/50 border-slate-800 text-slate-400 opacity-60';
        }
      } else if (isSelected) {
        cardStyle = 'bg-indigo-600/30 border-indigo-400 text-white ring-2 ring-indigo-400/50';
        badgeStyle = 'bg-indigo-500 text-white border-indigo-400';
        statusIcon = '✓';
      } else if (isLocked) {
        cardStyle = 'bg-slate-900/60 border-slate-800 text-slate-400 opacity-70';
      }

      const btn = document.createElement('button');
      btn.type = 'button';
      btn.disabled = isLocked;
      btn.className = `w-full min-h-[3.75rem] flex items-center justify-between gap-3 p-4 rounded-2xl border-2 text-left transition ${cardStyle} ${isLocked ? 'cursor-default' : 'cursor-pointer active:scale-[0.99]'}`;

      const left = document.createElement('div');
      left.className = 'flex items-center gap-3 min-w-0';

      const letterEl = document.createElement('span');
      letterEl.className = `w-9 h-9 rounded-xl border flex items-center justify-center font-black text-sm shrink-0 ${badgeStyle}`;
      letterEl.textContent = letter;
      left.appendChild(letterEl);

      const textEl = document.createElement('span');
      textEl.className = 'text-base font-semibold leading-snug break-words';
      textEl.textContent = opt.option_text;
      left.appendChild(textEl);

      btn.appendChild(left);

      if (statusIcon) {
        const iconEl = document.createElement('span');
        iconEl.className = 'text-sm font-extrabold shrink-0';
        iconEl.textContent = statusIcon;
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
      el.answerSubmitBtn.textContent = 'Answer Submitted ✓';
      el.answerSubmitBtn.className = 'w-full min-h-12 px-4 py-3 rounded-2xl text-base font-bold bg-emerald-500/15 text-emerald-300 border border-emerald-500/30 cursor-default';
    } else if (state.selectedOptionIndex !== null) {
      el.answerSubmitBtn.textContent = 'Submit Answer';
      el.answerSubmitBtn.className = 'w-full min-h-12 px-4 py-3 rounded-2xl text-base font-bold bg-indigo-600 hover:bg-indigo-500 text-white shadow transition cursor-pointer disabled:bg-slate-800 disabled:text-slate-500 disabled:border-slate-700 disabled:shadow-none disabled:cursor-not-allowed';
    } else {
      el.answerSubmitBtn.textContent = 'Select an answer';
      el.answerSubmitBtn.className = 'w-full min-h-12 px-4 py-3 rounded-2xl text-base font-bold bg-slate-800 text-slate-500 border border-slate-700 cursor-not-allowed transition';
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
      targetEl.innerHTML = '<div class="text-sm text-slate-400 text-center py-2">No scores recorded.</div>';
      return;
    }

    targetEl.innerHTML = entries
      .slice(0, limit)
      .map((entry, idx) => {
        const isMe = entry.client_id === myClientID;
        const medal = idx === 0 ? '🥇' : idx === 1 ? '🥈' : idx === 2 ? '🥉' : `#${entry.rank}`;
        const rowCls = isMe
          ? 'bg-indigo-600/25 border-indigo-400/60'
          : 'bg-slate-800/70 border-slate-700/80';
        return `<div class="flex items-center justify-between px-4 py-2.5 rounded-xl border ${rowCls}">
          <div class="flex items-center gap-2.5 min-w-0">
            <span class="w-7 text-center font-bold text-amber-300 shrink-0">${medal}</span>
            <span class="text-sm font-semibold text-white truncate">${escapeHTML(entry.nickname)}${isMe ? ' (You)' : ''}</span>
          </div>
          <div class="text-sm font-extrabold text-emerald-300 shrink-0">${entry.score} pts</div>
        </div>`;
      })
      .join('');
  }

  function renderAnswerReview(targetEl, review) {
    targetEl.innerHTML = '';
    review.questions.forEach((question, questionIndex) => {
      const card = document.createElement('article');
      card.className = 'rounded-2xl border border-slate-800 bg-slate-900 p-4 space-y-3';

      const title = document.createElement('h3');
      title.className = 'text-sm font-bold text-white leading-relaxed';
      title.textContent = `${questionIndex + 1}. ${question.text}`;
      card.appendChild(title);

      const options = document.createElement('div');
      options.className = 'space-y-2';
      question.options.forEach((option, optionIndex) => {
        const isCorrect = optionIndex === question.correct_index;
        const isSelected = question.selected_option === optionIndex;
        const row = document.createElement('div');
        row.className = `flex items-start justify-between gap-3 rounded-xl border px-3 py-2.5 text-sm ${
          isCorrect
            ? 'border-emerald-500/50 bg-emerald-500/10 text-emerald-100'
            : isSelected
              ? 'border-rose-500/50 bg-rose-500/10 text-rose-100'
              : 'border-slate-800 bg-slate-950/50 text-slate-300'
        }`;

        const label = document.createElement('span');
        label.className = 'min-w-0 break-words';
        label.textContent = `${String.fromCharCode(65 + optionIndex)}. ${option.text}`;
        row.appendChild(label);

        const detail = document.createElement('span');
        detail.className = 'shrink-0 text-right text-xs font-semibold';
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
      outcome.className = 'text-xs font-semibold text-slate-400';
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
      el.qaList.innerHTML = '<div class="text-sm text-slate-400 text-center py-8 bg-slate-900/60 border border-slate-800 rounded-2xl">No questions posted yet. Be the first to ask!</div>';
      return;
    }

    el.qaList.innerHTML = '';
    items.forEach((item) => {
      const hasUpvoted = Array.isArray(item.upvoter_ids) && item.upvoter_ids.includes(myClientID);

      const card = document.createElement('div');
      card.className = `p-4 rounded-2xl border space-y-2.5 ${
        item.is_answered
          ? 'bg-emerald-950/25 border-emerald-500/30'
          : 'bg-slate-900 border-slate-800'
      }`;

      const top = document.createElement('div');
      top.className = 'flex items-center justify-between gap-2';

      const authorWrap = document.createElement('div');
      authorWrap.className = 'flex items-center gap-2 min-w-0';
      const author = document.createElement('span');
      author.className = 'text-xs font-bold text-indigo-300 truncate';
      author.textContent = item.student_nickname || 'Student';
      authorWrap.appendChild(author);

      if (item.is_answered) {
        const ansPill = document.createElement('span');
        ansPill.className = 'px-2 py-0.5 rounded-full text-[11px] font-bold bg-emerald-500/20 text-emerald-300 border border-emerald-500/30';
        ansPill.textContent = '✓ Answered';
        authorWrap.appendChild(ansPill);
      }
      top.appendChild(authorWrap);

      const upvoteBtn = document.createElement('button');
      upvoteBtn.type = 'button';
      upvoteBtn.className = hasUpvoted
        ? 'inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs font-extrabold bg-indigo-600 text-white shadow cursor-pointer transition'
        : 'inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs font-bold bg-slate-800 text-slate-200 border border-slate-700 hover:border-indigo-400 cursor-pointer transition';
      upvoteBtn.textContent = `▲ ${item.upvotes}`;
      upvoteBtn.addEventListener('click', () => {
        sendWS('QA_UPVOTE', { qa_id: item.id });
      });
      top.appendChild(upvoteBtn);

      card.appendChild(top);

      const body = document.createElement('p');
      body.className = 'text-sm text-slate-100 leading-relaxed break-words';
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
          sessionStorage.setItem(CLIENT_ID_KEY, myClientID);
        }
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
        showPlayError(p.message || 'Action rejected by server.');
        break;
    }
  }

  async function joinRoom(pin, nickname) {
    showJoinError('');
    el.joinSubmitBtn.disabled = true;
    el.joinSubmitBtn.textContent = 'Connecting...';

    try {
      const res = await fetch(`/api/sessions/${encodeURIComponent(pin)}`);
      const data = await res.json();
      if (!res.ok) {
        throw new Error(data.error || 'Session not found. Check your 6-digit PIN.');
      }

      currentPin = pin;
      currentNickname = nickname;
      sessionStorage.setItem(SESSION_KEY, JSON.stringify({ pin, nickname }));

      const url = new URL(window.location.href);
      url.searchParams.set('pin', pin);
      window.history.replaceState({}, '', url.toString());

      el.joinScreen.classList.add('hidden');
      el.playScreen.classList.remove('hidden');
      showPlayError('');
      switchTab('quiz');

      const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      let wsURL = `${proto}//${window.location.host}/ws/sessions/${encodeURIComponent(pin)}?role=student&nickname=${encodeURIComponent(nickname)}&client_id=${encodeURIComponent(myClientID)}`;
      if (authToken) {
        wsURL += `&token=${encodeURIComponent(authToken)}`;
      }

      setConnStatus(false);
      ws = new WebSocket(wsURL);
      ws.onopen = () => setConnStatus(true);
      ws.onclose = () => {
        setConnStatus(false);
        if (!intentionalLeave) showPlayError('Connection lost. Please rejoin the session.');
      };
      ws.onerror = () => {
        if (!intentionalLeave) showPlayError('WebSocket connection error occurred.');
      };
      ws.onmessage = (event) => {
        try {
          handleMessage(JSON.parse(event.data));
        } catch (_) {
          // Ignore malformed JSON
        }
      };
    } catch (err) {
      showJoinError(err.message || 'Unable to join session.');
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
    timerDeadline = null;
    if (ws && ws.readyState === WebSocket.OPEN) {
      sendWS('LEAVE_SESSION');
      ws.close(1000, 'Student left quiz');
    } else if (ws) {
      ws.close(1000, 'Student left quiz');
    }
    ws = null;
    sessionStorage.removeItem(SESSION_KEY);
    sessionStorage.removeItem(CLIENT_ID_KEY);
    window.location.replace(authRole === 'student' ? '/student' : '/join');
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
  try {
    const savedRaw = sessionStorage.getItem(SESSION_KEY);
    if (savedRaw) {
      const saved = JSON.parse(savedRaw);
      if (saved && saved.pin && saved.nickname && (!urlPin || urlPin === saved.pin)) {
        el.joinPin.value = saved.pin;
        el.joinNickname.value = saved.nickname;
        joined = true;
        await joinRoom(saved.pin, saved.nickname);
      }
    }
  } catch (_) {
    sessionStorage.removeItem(SESSION_KEY);
  }

  if (!joined && autoJoin && /^\d{6}$/.test(urlPin) && el.joinNickname.value.trim()) {
    await joinRoom(urlPin, el.joinNickname.value.trim());
  }
});
