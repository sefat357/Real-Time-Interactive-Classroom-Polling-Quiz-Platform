import { api, getToken } from './api.js';

const OPTION_COLORS = [
  'rgba(99, 102, 241, 0.85)',  // Indigo
  'rgba(14, 165, 233, 0.85)',  // Sky
  'rgba(245, 158, 11, 0.85)',  // Amber
  'rgba(236, 72, 153, 0.85)',  // Pink
  'rgba(168, 85, 247, 0.85)',  // Purple
  'rgba(20, 184, 166, 0.85)',  // Teal
];

const CORRECT_COLOR = 'rgba(16, 185, 129, 0.95)';
const DIMMED_COLOR = 'rgba(100, 116, 139, 0.45)';

function escapeHTML(str) {
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function initHostView({ onExit }) {
  const el = {
    exitBtn: document.getElementById('host-exit-btn'),
    quizTitle: document.getElementById('host-quiz-title'),
    statusBadge: document.getElementById('host-status-badge'),
    connBadge: document.getElementById('host-conn-badge'),
    pinBadge: document.getElementById('host-pin-badge'),
    participantCount: document.getElementById('host-participant-count'),
    errorBanner: document.getElementById('host-error'),

    // Stage panels
    lobbyPanel: document.getElementById('host-lobby-panel'),
    questionPanel: document.getElementById('host-question-panel'),
    completedPanel: document.getElementById('host-completed-panel'),

    // Lobby elements
    lobbyPin: document.getElementById('host-lobby-pin'),
    qrBox: document.getElementById('host-qr-box'),
    joinUrlText: document.getElementById('host-join-url'),
    copyUrlBtn: document.getElementById('host-copy-url-btn'),
    rosterList: document.getElementById('host-roster'),
    startQuizBtn: document.getElementById('host-start-btn'),

    // Question / Reveal elements
    qProgress: document.getElementById('host-q-progress'),
    responseCount: document.getElementById('host-response-count'),
    timerText: document.getElementById('host-timer-text'),
    timerBar: document.getElementById('host-timer-bar'),
    questionText: document.getElementById('host-question-text'),
    tallyCanvas: document.getElementById('host-tally-chart'),
    revealBanner: document.getElementById('host-reveal-banner'),
    leaderboardWrap: document.getElementById('host-leaderboard-wrap'),
    leaderboardList: document.getElementById('host-leaderboard-list'),
    revealNowBtn: document.getElementById('host-reveal-btn'),
    nextQuestionBtn: document.getElementById('host-next-btn'),
    endSessionBtn: document.getElementById('host-end-btn'),

    // Completed elements
    finalLeaderboard: document.getElementById('host-final-leaderboard'),
    revealAnswersBtn: document.getElementById('host-reveal-answers-btn'),
    answersRevealedBadge: document.getElementById('host-answers-revealed-badge'),
    answerReview: document.getElementById('host-answer-review'),
    downloadCsvBtn: document.getElementById('host-download-csv-btn'),
    downloadPdfBtn: document.getElementById('host-download-pdf-btn'),
    completedBackBtn: document.getElementById('host-completed-back-btn'),

    // Q&A sidebar
    qaCount: document.getElementById('host-qa-count'),
    qaList: document.getElementById('host-qa-list'),
  };

  let ws = null;
  let currentPin = '';
  let chartInstance = null;
  let state = {
    sessionId: '',
    status: 'LOBBY',
    answersRevealed: false,
    quizTitle: '',
    currentQuestionIndex: -1,
    totalQuestions: 0,
    participantCount: 0,
    remainingSec: 0,
    totalSec: 30,
    currentQuestion: null,
    tallies: {},
    correctOptionId: '',
    participants: [],
    leaderboard: [],
    qaItems: [],
  };

  function showError(msg) {
    if (!msg) {
      el.errorBanner.classList.add('hidden');
      el.errorBanner.textContent = '';
      return;
    }
    el.errorBanner.textContent = msg;
    el.errorBanner.classList.remove('hidden');
  }

  function sendWS(type, payload) {
    if (!ws || ws.readyState !== WebSocket.OPEN) {
      showError('WebSocket connection is not open.');
      return;
    }
    ws.send(JSON.stringify(payload !== undefined ? { type, payload } : { type }));
  }

  function setConnectionStatus(text, isConnected) {
    el.connBadge.textContent = text;
    el.connBadge.className = isConnected
      ? 'inline-flex items-center px-2.5 py-1 rounded-full text-xs font-semibold bg-emerald-500/20 text-emerald-300 border border-emerald-500/30'
      : 'inline-flex items-center px-2.5 py-1 rounded-full text-xs font-semibold bg-amber-500/20 text-amber-300 border border-amber-500/30';
  }

  function renderQRCode(pin) {
    const joinURL = `${window.location.origin}/join?pin=${encodeURIComponent(pin)}`;
    el.joinUrlText.textContent = joinURL;
    el.qrBox.innerHTML = '';

    if (window.QRCode && typeof window.QRCode.toString === 'function') {
      window.QRCode.toString(joinURL, {
        type: 'svg',
        width: 220,
        margin: 2,
        color: { dark: '#0f172a', light: '#ffffff' },
      })
        .then((svg) => {
          el.qrBox.innerHTML = svg;
          const svgEl = el.qrBox.querySelector('svg');
          if (svgEl) {
            svgEl.classList.add('w-52', 'h-52', 'rounded-xl');
          }
        })
        .catch(() => {
          el.qrBox.innerHTML = '<div class="text-xs text-rose-500 p-4">Failed to render QR</div>';
        });
    } else {
      el.qrBox.innerHTML = '<div class="text-xs text-slate-600 p-4">QR unavailable</div>';
    }
  }

  function ensureChart() {
    if (chartInstance) return chartInstance;
    if (!window.Chart) return null;

    const ctx = el.tallyCanvas.getContext('2d');
    chartInstance = new window.Chart(ctx, {
      type: 'bar',
      data: {
        labels: [],
        datasets: [
          {
            label: 'Responses',
            data: [],
            backgroundColor: [],
            borderRadius: 10,
            borderSkipped: false,
            maxBarThickness: 72,
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        animation: { duration: 220 },
        plugins: {
          legend: { display: false },
          tooltip: {
            backgroundColor: '#0f172a',
            titleColor: '#f8fafc',
            bodyColor: '#e2e8f0',
            padding: 10,
          },
        },
        scales: {
          x: {
            ticks: { color: '#e2e8f0', font: { size: 15, weight: 'bold' } },
            grid: { display: false },
          },
          y: {
            beginAtZero: true,
            ticks: {
              stepSize: 1,
              precision: 0,
              color: '#94a3b8',
              font: { size: 13 },
            },
            grid: { color: 'rgba(148, 163, 184, 0.14)' },
          },
        },
      },
    });
    return chartInstance;
  }

  function updateChartInPlace() {
    const q = state.currentQuestion;
    if (!q || !q.options) return;

    const chart = ensureChart();
    if (!chart) return;

    const labels = q.options.map((opt, idx) => `${String.fromCharCode(65 + idx)}. ${opt.option_text}`);
    const values = q.options.map((opt) => state.tallies[opt.id] || 0);
    const isReveal = state.status === 'QUESTION_REVEAL' && Boolean(state.correctOptionId);

    const colors = q.options.map((opt, idx) => {
      if (isReveal) {
        return opt.id === state.correctOptionId ? CORRECT_COLOR : DIMMED_COLOR;
      }
      return OPTION_COLORS[idx % OPTION_COLORS.length];
    });

    chart.data.labels = labels;
    chart.data.datasets[0].data = values;
    chart.data.datasets[0].backgroundColor = colors;
    chart.update();
  }

  function updateTimerDisplay() {
    const total = Math.max(1, state.totalSec || 30);
    const rem = Math.max(0, state.remainingSec || 0);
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

  function renderRoster() {
    if (!state.participants || state.participants.length === 0) {
      el.rosterList.innerHTML = '<span class="text-sm text-slate-400">Waiting for students to scan the QR code or enter the PIN...</span>';
      return;
    }

    el.rosterList.innerHTML = state.participants
      .map((p) => {
        const cls = p.connected
          ? 'bg-indigo-500/20 border-indigo-400/40 text-indigo-100'
          : 'bg-slate-800/70 border-slate-700 text-slate-400 opacity-70';
        const dot = p.connected ? 'bg-emerald-400' : 'bg-slate-500';
        return `<span class="inline-flex items-center gap-2 px-3.5 py-2 rounded-xl border text-sm font-medium ${cls}">
          <span class="w-2 h-2 rounded-full ${dot}"></span>
          ${escapeHTML(p.nickname)}
        </span>`;
      })
      .join('');
  }

  function renderLeaderboard(targetEl, entries, limit = 5) {
    if (!entries || entries.length === 0) {
      targetEl.innerHTML = '<div class="text-sm text-slate-400 py-2">No participant scores yet.</div>';
      return;
    }
    const top = entries.slice(0, limit);
    targetEl.innerHTML = top
      .map((entry, idx) => {
        const medal = idx === 0 ? '🥇' : idx === 1 ? '🥈' : idx === 2 ? '🥉' : `#${entry.rank}`;
        return `<div class="flex items-center justify-between px-4 py-2.5 rounded-xl bg-slate-800/80 border border-slate-700/80">
          <div class="flex items-center gap-3">
            <span class="w-8 text-center font-bold text-base text-amber-300">${medal}</span>
            <span class="font-semibold text-white">${escapeHTML(entry.nickname)}</span>
          </div>
          <div class="text-right">
            <span class="font-bold text-emerald-300">${entry.score}</span>
            <span class="text-xs text-slate-400 ml-1">pts</span>
          </div>
        </div>`;
      })
      .join('');
  }

  function renderAnswerReview(review) {
    el.answerReview.innerHTML = '';
    review.questions.forEach((question, questionIndex) => {
      const card = document.createElement('article');
      card.className = 'rounded-2xl border border-slate-800 bg-slate-950/50 p-4 space-y-3';
      const title = document.createElement('h3');
      title.className = 'text-sm font-bold text-white leading-relaxed';
      title.textContent = `${questionIndex + 1}. ${question.text}`;
      card.appendChild(title);

      const options = document.createElement('div');
      options.className = 'space-y-2';
      question.options.forEach((option, optionIndex) => {
        const row = document.createElement('div');
        const correct = optionIndex === question.correct_index;
        row.className = `flex items-start justify-between gap-3 rounded-xl border px-3 py-2.5 text-sm ${
          correct
            ? 'border-emerald-500/50 bg-emerald-500/10 text-emerald-100'
            : 'border-slate-800 bg-slate-900 text-slate-300'
        }`;
        const label = document.createElement('span');
        label.className = 'min-w-0 break-words';
        label.textContent = `${String.fromCharCode(65 + optionIndex)}. ${option.text}`;
        row.appendChild(label);
        const count = document.createElement('span');
        count.className = 'shrink-0 text-xs font-semibold';
        count.textContent = correct ? `Correct · ${option.count} picked` : `${option.count} picked`;
        row.appendChild(count);
        options.appendChild(row);
      });
      card.appendChild(options);
      el.answerReview.appendChild(card);
    });
  }

  async function loadAnswerReview() {
    if (!state.sessionId) return;
    try {
      const review = await api.getSessionReview(state.sessionId);
      renderAnswerReview(review);
    } catch (err) {
      showError(err.message || 'Unable to load answer key.');
    }
  }

  function renderQA() {
    const items = state.qaItems || [];
    el.qaCount.textContent = String(items.length);

    if (items.length === 0) {
      el.qaList.innerHTML = '<div class="text-sm text-slate-400 text-center py-8">No student questions yet. Questions submitted by students appear here ranked by upvotes.</div>';
      return;
    }

    el.qaList.innerHTML = '';
    items.forEach((item) => {
      const card = document.createElement('div');
      card.className = `p-3.5 rounded-xl border transition ${
        item.is_answered
          ? 'bg-emerald-950/30 border-emerald-500/30 opacity-75'
          : 'bg-slate-800/80 border-slate-700'
      }`;

      const topRow = document.createElement('div');
      topRow.className = 'flex items-start justify-between gap-2 mb-2';

      const author = document.createElement('div');
      author.className = 'text-xs font-semibold text-indigo-300';
      author.textContent = item.student_nickname || 'Student';
      topRow.appendChild(author);

      const upvotes = document.createElement('span');
      upvotes.className = 'inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-bold bg-indigo-500/20 text-indigo-200 border border-indigo-400/30';
      upvotes.textContent = `▲ ${item.upvotes}`;
      topRow.appendChild(upvotes);
      card.appendChild(topRow);

      const text = document.createElement('p');
      text.className = 'text-sm text-slate-100 leading-relaxed mb-3';
      text.textContent = item.content;
      card.appendChild(text);

      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = item.is_answered
        ? 'w-full py-1.5 px-3 rounded-lg text-xs font-semibold bg-emerald-500/20 text-emerald-300 border border-emerald-500/40 hover:bg-emerald-500/30 transition'
        : 'w-full py-1.5 px-3 rounded-lg text-xs font-semibold bg-slate-700 text-slate-200 hover:bg-slate-600 transition';
      btn.textContent = item.is_answered ? '✓ Answered (Undo)' : 'Mark Answered';
      btn.addEventListener('click', () => {
        sendWS('QA_MARK_ANSWERED', { qa_id: item.id, is_answered: !item.is_answered });
      });
      card.appendChild(btn);

      el.qaList.appendChild(card);
    });
  }

  function renderStage() {
    el.quizTitle.textContent = state.quizTitle || 'Live Session';
    el.statusBadge.textContent = state.status;
    el.pinBadge.textContent = `PIN ${currentPin}`;
    el.participantCount.textContent = `${state.participantCount} Joined`;

    el.lobbyPanel.classList.add('hidden');
    el.questionPanel.classList.add('hidden');
    el.completedPanel.classList.add('hidden');

    if (state.status === 'LOBBY') {
      el.lobbyPanel.classList.remove('hidden');
      el.lobbyPin.textContent = currentPin;
      el.startQuizBtn.disabled = state.totalQuestions === 0;
      renderRoster();
    } else if (state.status === 'QUESTION_ACTIVE' || state.status === 'QUESTION_CLOSED') {
      el.questionPanel.classList.remove('hidden');
      const q = state.currentQuestion;
      el.qProgress.textContent = `Question ${state.currentQuestionIndex + 1} of ${state.totalQuestions}`;
      el.questionText.textContent = q ? q.question_text : '';

      const totalResp = Object.values(state.tallies || {}).reduce((acc, v) => acc + v, 0);
      el.responseCount.textContent = `${totalResp} / ${state.participantCount} Answered`;

      updateTimerDisplay();
      updateChartInPlace();

      if (state.status === 'QUESTION_ACTIVE') {
        el.revealNowBtn.classList.remove('hidden');
        el.nextQuestionBtn.classList.add('hidden');
        el.revealBanner.classList.add('hidden');
        el.leaderboardWrap.classList.add('hidden');
      } else {
        el.revealNowBtn.classList.add('hidden');
        el.nextQuestionBtn.classList.remove('hidden');
        const isLast = state.currentQuestionIndex + 1 >= state.totalQuestions;
        el.nextQuestionBtn.textContent = isLast ? 'End Quiz →' : 'Next Question →';
        el.revealBanner.textContent = `Question closed. ${totalResp} responses received. Ready for the next question or end of quiz.`;
        el.revealBanner.classList.remove('hidden');
        el.leaderboardWrap.classList.add('hidden');
      }
    } else if (state.status === 'COMPLETED') {
      el.completedPanel.classList.remove('hidden');
      renderLeaderboard(el.finalLeaderboard, state.leaderboard, 10);
      el.revealAnswersBtn.textContent = state.answersRevealed ? 'Hide Answers from Students' : 'Reveal Answers to Students';
      el.revealAnswersBtn.className = state.answersRevealed
        ? 'px-4 py-2.5 rounded-xl text-sm font-bold bg-emerald-600 hover:bg-emerald-500 text-white transition cursor-pointer'
        : 'px-4 py-2.5 rounded-xl text-sm font-bold bg-amber-500 hover:bg-amber-400 text-slate-950 transition cursor-pointer';
      el.answersRevealedBadge.classList.toggle('hidden', !state.answersRevealed);
    }

    renderQA();
  }

  function handleMessage(env) {
    const p = env.payload || {};
    switch (env.type) {
      case 'ROOM_STATE':
        state.sessionId = p.session_id || state.sessionId;
        state.status = p.status || 'LOBBY';
        state.answersRevealed = Boolean(p.answers_revealed);
        state.quizTitle = p.quiz_title || state.quizTitle;
        state.currentQuestionIndex = p.current_question_index ?? -1;
        state.totalQuestions = p.total_questions || 0;
        state.participantCount = p.participant_count || 0;
        state.remainingSec = p.remaining_sec || 0;
        state.currentQuestion = p.current_question || null;
        state.totalSec = p.current_question ? p.current_question.time_limit_sec : 30;
        state.tallies = p.tallies || {};
        state.correctOptionId = p.correct_option_id || '';
        state.participants = p.participants || [];
        state.leaderboard = p.leaderboard || [];
        state.qaItems = p.qa_items || [];
        renderStage();
        if (state.status === 'COMPLETED') loadAnswerReview();
        break;

      case 'PARTICIPANT_UPDATE':
        state.participantCount = p.participant_count || 0;
        state.participants = p.participants || [];
        el.participantCount.textContent = `${state.participantCount} Joined`;
        if (state.status === 'LOBBY') {
          renderRoster();
        } else {
          const totalResp = Object.values(state.tallies || {}).reduce((acc, v) => acc + v, 0);
          el.responseCount.textContent = `${totalResp} / ${state.participantCount} Answered`;
        }
        break;

      case 'QUESTION_STARTED':
        showError('');
        state.status = 'QUESTION_ACTIVE';
        state.currentQuestionIndex = p.question_index ?? 0;
        state.totalQuestions = p.total_questions || state.totalQuestions;
        state.currentQuestion = p.question;
        state.remainingSec = p.remaining_sec || (p.question ? p.question.time_limit_sec : 30);
        state.totalSec = p.question ? p.question.time_limit_sec : 30;
        state.correctOptionId = '';
        state.tallies = {};
        if (p.question && p.question.options) {
          p.question.options.forEach((o) => {
            state.tallies[o.id] = 0;
          });
        }
        renderStage();
        break;

      case 'TIMER_TICK':
        state.remainingSec = p.remaining_sec ?? 0;
        state.totalSec = p.total_sec || state.totalSec;
        updateTimerDisplay();
        break;

      case 'TALLY_UPDATE': {
        state.tallies = p.tallies || {};
        if (typeof p.participant_count === 'number') {
          state.participantCount = p.participant_count;
          el.participantCount.textContent = `${state.participantCount} Joined`;
        }
        const totalResp = p.total_responses ?? Object.values(state.tallies).reduce((acc, v) => acc + v, 0);
        el.responseCount.textContent = `${totalResp} / ${state.participantCount} Answered`;
        updateChartInPlace();
        break;
      }

      case 'QUESTION_CLOSED':
      case 'QUESTION_RESULT':
        state.status = 'QUESTION_CLOSED';
        state.remainingSec = 0;
        state.correctOptionId = '';
        state.tallies = p.tallies || state.tallies;
        renderStage();
        break;

      case 'QA_UPDATE':
        state.qaItems = p.items || [];
        renderQA();
        break;

      case 'SESSION_END':
        state.sessionId = p.session_id || state.sessionId;
        state.status = 'COMPLETED';
        state.answersRevealed = Boolean(p.answers_revealed);
        state.leaderboard = p.leaderboard || [];
        state.qaItems = p.qa_items || state.qaItems;
        renderStage();
        loadAnswerReview();
        break;

      case 'ANSWERS_REVEALED':
        if (p.session_id && p.session_id !== state.sessionId) break;
        state.answersRevealed = Boolean(p.answers_revealed);
        renderStage();
        break;

      case 'ERROR':
        showError(p.message || 'Server error');
        break;
    }
  }

  function connect(pin, quizTitle = '') {
    disconnect();
    currentPin = pin;
    state = {
      sessionId: '',
      status: 'LOBBY',
      answersRevealed: false,
      quizTitle,
      currentQuestionIndex: -1,
      totalQuestions: 0,
      participantCount: 0,
      remainingSec: 0,
      totalSec: 30,
      currentQuestion: null,
      tallies: {},
      correctOptionId: '',
      participants: [],
      leaderboard: [],
      qaItems: [],
    };
    el.answerReview.innerHTML = '';
    showError('');
    renderQRCode(pin);
    renderStage();

    const token = getToken();
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsURL = `${proto}//${window.location.host}/ws/sessions/${encodeURIComponent(pin)}?role=host&token=${encodeURIComponent(token)}`;

    setConnectionStatus('Connecting...', false);
    ws = new WebSocket(wsURL);

    ws.onopen = () => {
      setConnectionStatus('Live Connected', true);
    };

    ws.onmessage = (event) => {
      try {
        const env = JSON.parse(event.data);
        handleMessage(env);
      } catch (_) {
        // Ignore malformed frame
      }
    };

    ws.onclose = () => {
      setConnectionStatus('Disconnected', false);
    };

    ws.onerror = () => {
      showError('WebSocket connection error occurred.');
    };
  }

  function disconnect() {
    if (ws) {
      ws.onclose = null;
      ws.close();
      ws = null;
    }
    if (chartInstance) {
      chartInstance.destroy();
      chartInstance = null;
    }
  }

  el.startQuizBtn.addEventListener('click', () => sendWS('START_QUESTION'));
  el.revealNowBtn.addEventListener('click', () => sendWS('CLOSE_QUESTION'));
  el.nextQuestionBtn.addEventListener('click', () => sendWS('NEXT_QUESTION'));
  el.endSessionBtn.addEventListener('click', () => sendWS('END_SESSION'));

  el.revealAnswersBtn.addEventListener('click', async () => {
    if (!state.sessionId || state.status !== 'COMPLETED') return;
    const revealed = !state.answersRevealed;
    el.revealAnswersBtn.disabled = true;
    try {
      const result = await api.setSessionAnswersRevealed(state.sessionId, revealed);
      state.answersRevealed = Boolean(result.answers_revealed);
      renderStage();
    } catch (err) {
      showError(err.message || 'Unable to update answer visibility.');
    } finally {
      el.revealAnswersBtn.disabled = false;
    }
  });

  el.copyUrlBtn.addEventListener('click', async () => {
    const url = el.joinUrlText.textContent;
    if (!url) return;
    try {
      await navigator.clipboard.writeText(url);
      el.copyUrlBtn.textContent = 'Copied!';
      setTimeout(() => {
        el.copyUrlBtn.textContent = 'Copy Join URL';
      }, 1500);
    } catch (_) {
      // Clipboard API fallback ignored
    }
  });

  const handleExit = () => {
    disconnect();
    if (typeof onExit === 'function') onExit();
  };
  el.exitBtn.addEventListener('click', handleExit);
  el.completedBackBtn.addEventListener('click', handleExit);

  async function triggerReportDownload(btn, format) {
    if (!state.sessionId) {
      showError('Session ID unavailable for report download.');
      return;
    }
    const orig = btn.textContent;
    btn.disabled = true;
    btn.textContent = 'Generating...';
    try {
      await api.downloadSessionReport(state.sessionId, format, `session-${currentPin}-report.${format}`);
    } catch (err) {
      showError(err.message || `Failed to download ${format.toUpperCase()} report.`);
    } finally {
      btn.disabled = false;
      btn.textContent = orig;
    }
  }

  el.downloadCsvBtn.addEventListener('click', () => triggerReportDownload(el.downloadCsvBtn, 'csv'));
  el.downloadPdfBtn.addEventListener('click', () => triggerReportDownload(el.downloadPdfBtn, 'pdf'));

  return { connect, disconnect };
}
