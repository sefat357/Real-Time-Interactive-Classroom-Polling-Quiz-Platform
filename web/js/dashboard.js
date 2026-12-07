import { api, getToken, setToken, clearToken, setUnauthorizedHandler } from './api.js';
import { initQuizBuilder } from './quiz-builder.js';
import { initHostView } from './host.js';
import { downloadReviewReport, printReviewReport } from './review-export.js';

function escapeHTML(str) {
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function statusBadgeClass(status) {
  switch (status) {
    case 'LOBBY':
      return 'bg-sky-500/20 text-sky-300 border-sky-500/30';
    case 'QUESTION_ACTIVE':
      return 'bg-emerald-500/20 text-emerald-300 border-emerald-500/30';
    case 'QUESTION_REVEAL':
      return 'bg-amber-500/20 text-amber-300 border-amber-500/30';
    case 'QUESTION_CLOSED':
      return 'bg-amber-500/20 text-amber-300 border-amber-500/30';
    default:
      return 'bg-slate-700/60 text-slate-300 border-slate-600';
  }
}

document.addEventListener('DOMContentLoaded', async () => {
  const navBar = document.getElementById('top-nav');
  const userNameEl = document.getElementById('nav-user-name');
  const navRoleBadge = document.getElementById('nav-role-badge');
  const navDashboardBtn = document.getElementById('nav-dashboard-btn');
  const navNewQuizBtn = document.getElementById('nav-new-quiz-btn');
  const navLogoutBtn = document.getElementById('nav-logout-btn');

  const views = {
    auth: document.getElementById('auth-view'),
    dashboard: document.getElementById('dashboard-view'),
    student: document.getElementById('student-dashboard-view'),
    builder: document.getElementById('builder-view'),
    host: document.getElementById('host-view'),
  };

  // Auth elements
  const tabLogin = document.getElementById('tab-login');
  const tabRegister = document.getElementById('tab-register');
  const authForm = document.getElementById('auth-form');
  const authNameGroup = document.getElementById('auth-name-group');
  const authNameInput = document.getElementById('auth-name');
  const authEmailInput = document.getElementById('auth-email');
  const authPasswordInput = document.getElementById('auth-password');
  const authConfirmGroup = document.getElementById('auth-confirm-group');
  const authConfirmInput = document.getElementById('auth-confirm-password');
  const authRoleGroup = document.getElementById('auth-role-group');
  const roleCards = Array.from(document.querySelectorAll('[data-role-card]'));
  const authSubmitBtn = document.getElementById('auth-submit-btn');
  const authError = document.getElementById('auth-error');

  // Instructor Dashboard elements
  const dashError = document.getElementById('dash-error');
  const dashSuccess = document.getElementById('dash-success');
  const dashNewQuizBtn = document.getElementById('dash-new-quiz-btn');
  const quizzesGrid = document.getElementById('quizzes-grid');
  const sessionsTableBody = document.getElementById('sessions-table-body');
  const statQuizzes = document.getElementById('stat-quizzes');
  const statSessions = document.getElementById('stat-sessions');
  const statActive = document.getElementById('stat-active');

  // Student Dashboard elements
  const stuDashError = document.getElementById('stu-dash-error');
  const stuDashJoinError = document.getElementById('stu-dash-join-error');
  const stuDashJoinForm = document.getElementById('stu-dash-join-form');
  const stuDashPinInput = document.getElementById('stu-dash-pin');
  const stuStatQuizzes = document.getElementById('stu-stat-quizzes');
  const stuStatPoints = document.getElementById('stu-stat-points');
  const stuStatRank = document.getElementById('stu-stat-rank');
  const stuHistoryList = document.getElementById('stu-history-list');
  const stuRefreshHistoryBtn = document.getElementById('stu-refresh-history-btn');
  const reviewModal = document.getElementById('review-modal');
  const reviewModalTitle = document.getElementById('review-modal-title');
  const reviewModalBody = document.getElementById('review-modal-body');
  const reviewModalClose = document.getElementById('review-modal-close');
  const reviewModalExportActions = document.getElementById('review-modal-export-actions');
  const reviewModalDownloadBtn = document.getElementById('review-modal-download');
  const reviewModalPrintBtn = document.getElementById('review-modal-print');

  let authMode = 'login';
  let selectedRole = 'student';
  let currentUser = null;

  function showView(name) {
    Object.entries(views).forEach(([key, el]) => {
      if (key === name) {
        el.classList.remove('hidden');
      } else {
        el.classList.add('hidden');
      }
    });

    if (name === 'auth' || name === 'host') {
      navBar.classList.add('hidden');
    } else {
      navBar.classList.remove('hidden');
    }
  }

  function showAuthError(msg) {
    if (!msg) {
      authError.classList.add('hidden');
      authError.textContent = '';
      return;
    }
    authError.textContent = msg;
    authError.classList.remove('hidden');
  }

  function showDashError(msg) {
    dashSuccess.classList.add('hidden');
    if (!msg) {
      dashError.classList.add('hidden');
      dashError.textContent = '';
      return;
    }
    dashError.textContent = msg;
    dashError.classList.remove('hidden');
  }

  function showDashSuccess(msg) {
    showDashError('');
    dashSuccess.textContent = msg;
    dashSuccess.classList.toggle('hidden', !msg);
  }

  function showStuDashError(msg) {
    if (!msg) {
      stuDashError.classList.add('hidden');
      stuDashError.textContent = '';
      return;
    }
    stuDashError.textContent = msg;
    stuDashError.classList.remove('hidden');
  }

  function showStuJoinError(msg) {
    stuDashJoinError.textContent = msg;
    stuDashJoinError.classList.toggle('hidden', !msg);
    stuDashPinInput.setAttribute('aria-invalid', msg ? 'true' : 'false');
  }

  function renderReviewContents(review, showStudentResult) {
    reviewModalBody.innerHTML = '';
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
        const correct = optionIndex === question.correct_index;
        const selected = question.selected_option === optionIndex;
        const row = document.createElement('div');
        row.className = `flex items-start justify-between gap-3 rounded-xl border px-3 py-2.5 text-sm ${
          correct
            ? 'border-emerald-500/50 bg-emerald-500/10 text-emerald-100'
            : selected
              ? 'border-rose-500/50 bg-rose-500/10 text-rose-100'
              : 'border-slate-800 bg-slate-900 text-slate-300'
        }`;
        const label = document.createElement('span');
        label.className = 'min-w-0 break-words';
        label.textContent = `${String.fromCharCode(65 + optionIndex)}. ${option.text}`;
        row.appendChild(label);
        const detail = document.createElement('span');
        detail.className = 'shrink-0 text-right text-xs font-semibold';
        const tags = [];
        if (correct) tags.push('Correct');
        if (selected) tags.push('Your answer');
        tags.push(`${option.count} picked`);
        detail.textContent = tags.join(' · ');
        row.appendChild(detail);
        options.appendChild(row);
      });
      card.appendChild(options);

      if (showStudentResult && question.selected_option === null) {
        const outcome = document.createElement('p');
        outcome.className = 'text-xs font-semibold text-slate-400';
        outcome.textContent = 'No answer submitted';
        card.appendChild(outcome);
      } else if (showStudentResult) {
        const outcome = document.createElement('p');
        outcome.className = 'text-xs font-semibold text-slate-400';
        outcome.textContent = `${question.is_correct ? 'Correct' : 'Incorrect'} · ${question.points_earned} points earned`;
        card.appendChild(outcome);
      }
      reviewModalBody.appendChild(card);
    });
  }

  async function openReviewModal(sessionID, params = {}, title = 'Answer Review', reportMeta = {}) {
    reviewModalTitle.textContent = title;
    reviewModalBody.textContent = 'Loading answer review...';
    reviewModalExportActions.classList.add('hidden');
    reviewModalDownloadBtn.disabled = true;
    reviewModalPrintBtn.disabled = true;
    reviewModal.classList.remove('hidden');
    try {
      const review = await api.getSessionReview(sessionID, params);
      const isStudentReview = Boolean(currentUser && currentUser.role === 'student') || Boolean(params.participant_id || params.nickname);
      if (isStudentReview && !review.answers_revealed) {
        throw new Error('Answers have not been revealed by the instructor yet.');
      }
      renderReviewContents(review, Boolean(params.participant_id || params.nickname || (currentUser && currentUser.role === 'student')));
      if (isStudentReview) {
        const meta = {
          quizTitle: review.quiz_title || reportMeta.quizTitle,
          studentName: reportMeta.studentName || (currentUser && currentUser.name),
          score: reportMeta.score,
          rank: reportMeta.rank,
        };
        reviewModalDownloadBtn.onclick = () => downloadReviewReport(review, meta);
        reviewModalPrintBtn.onclick = () => printReviewReport(review, meta);
        reviewModalDownloadBtn.disabled = false;
        reviewModalPrintBtn.disabled = false;
        reviewModalExportActions.classList.remove('hidden');
      }
    } catch (err) {
      reviewModalBody.textContent = err.message || 'Unable to load answer review.';
      reviewModalExportActions.classList.add('hidden');
      reviewModalDownloadBtn.disabled = true;
      reviewModalPrintBtn.disabled = true;
    }
  }

  function setSelectedRole(role) {
    selectedRole = role === 'instructor' ? 'instructor' : 'student';
    roleCards.forEach((card) => {
      const cardRole = card.getAttribute('data-role-card');
      if (cardRole === selectedRole) {
        card.className = 'text-left p-3.5 rounded-2xl border-2 border-indigo-500 bg-indigo-500/15 transition cursor-pointer';
      } else {
        card.className = 'text-left p-3.5 rounded-2xl border-2 border-slate-700 bg-slate-800/70 hover:border-slate-500 transition cursor-pointer';
      }
    });
  }

  function setAuthMode(mode) {
    authMode = mode;
    showAuthError('');
    if (mode === 'login') {
      tabLogin.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg bg-indigo-600 text-white shadow cursor-pointer';
      tabRegister.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg text-slate-300 hover:text-white cursor-pointer';
      authNameGroup.classList.add('hidden');
      authConfirmGroup.classList.add('hidden');
      authRoleGroup.classList.add('hidden');
      authNameInput.required = false;
      authConfirmInput.required = false;
      authSubmitBtn.textContent = 'Log In';
    } else {
      tabRegister.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg bg-indigo-600 text-white shadow cursor-pointer';
      tabLogin.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg text-slate-300 hover:text-white cursor-pointer';
      authNameGroup.classList.remove('hidden');
      authConfirmGroup.classList.remove('hidden');
      authRoleGroup.classList.remove('hidden');
      authNameInput.required = true;
      authConfirmInput.required = true;
      authSubmitBtn.textContent = 'Create Account';
      setSelectedRole(selectedRole);
    }
  }

  const hostView = initHostView({
    onExit: async () => {
      showView('dashboard');
      await refreshDashboard();
    },
  });

  const builder = initQuizBuilder({
    onSaved: async (savedQuiz, wasEditing) => {
      showView('dashboard');
      await refreshDashboard();
      showDashSuccess(wasEditing ? 'Quiz changes saved.' : 'Quiz created.');
    },
    onCancel: () => {
      builder.reset();
      showView('dashboard');
    },
  });

  async function editQuiz(quizID) {
    showDashError('');
    try {
      const quiz = await api.getQuiz(quizID);
      builder.loadQuiz(quiz);
      showView('builder');
    } catch (err) {
      showDashError(err.message || 'Failed to load quiz for editing.');
    }
  }

  async function refreshDashboard() {
    showDashError('');
    try {
      const [quizzes, sessions] = await Promise.all([api.listQuizzes(), api.listSessions()]);
      renderQuizzes(quizzes || []);
      renderSessions(sessions || []);

      statQuizzes.textContent = String((quizzes || []).length);
      statSessions.textContent = String((sessions || []).length);
      const activeCount = (sessions || []).filter((s) => s.status !== 'COMPLETED').length;
      statActive.textContent = String(activeCount);
    } catch (err) {
      showDashError(err.message || 'Failed to load dashboard data.');
    }
  }

  function renderQuizzes(quizzes) {
    if (quizzes.length === 0) {
      quizzesGrid.innerHTML = `
        <div class="col-span-full bg-slate-900/60 border border-dashed border-slate-700 rounded-2xl p-10 text-center">
          <p class="text-slate-300 font-medium mb-2">No quizzes created yet</p>
          <p class="text-sm text-slate-400">Click "+ New Quiz" to build your first interactive quiz or classroom poll.</p>
        </div>
      `;
      return;
    }

    quizzesGrid.innerHTML = '';
    quizzes.forEach((quiz) => {
      const canEdit = quiz.can_edit !== false && Number(quiz.session_count || 0) === 0;
      const card = document.createElement('div');
      card.className = 'bg-slate-900/80 border border-slate-800 rounded-2xl p-5 flex flex-col justify-between gap-4 shadow-lg hover:border-slate-700 transition';

      const body = document.createElement('div');
      body.innerHTML = `
        <div class="flex items-start justify-between gap-2 mb-2">
          <h3 class="text-lg font-bold text-white leading-snug">${escapeHTML(quiz.title)}</h3>
          <span class="shrink-0 px-2.5 py-0.5 rounded-full text-xs font-semibold bg-indigo-500/20 text-indigo-300 border border-indigo-500/30">
            ${quiz.question_count || 0} Qs
          </span>
        </div>
        ${canEdit ? '' : '<span class="inline-flex mb-2 px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-slate-800 text-slate-400 border border-slate-700">Launched · historical sessions protected</span>'}
        <p class="text-sm text-slate-400 line-clamp-2">${escapeHTML(quiz.description || 'No description')}</p>
      `;
      card.appendChild(body);

      const actions = document.createElement('div');
      actions.className = 'flex flex-wrap items-center gap-2 pt-2 border-t border-slate-800';

      if (canEdit) {
        const editBtn = document.createElement('button');
        editBtn.type = 'button';
        editBtn.className = 'py-2 px-3 rounded-xl text-sm font-semibold text-indigo-300 hover:text-white bg-indigo-500/10 hover:bg-indigo-500/20 border border-indigo-500/30 transition cursor-pointer';
        editBtn.textContent = 'Edit';
        editBtn.addEventListener('click', () => editQuiz(quiz.id));
        actions.appendChild(editBtn);
      } else {
        const duplicateBtn = document.createElement('button');
        duplicateBtn.type = 'button';
        duplicateBtn.className = 'py-2 px-3 rounded-xl text-sm font-semibold text-emerald-300 hover:text-white bg-emerald-500/10 hover:bg-emerald-500/20 border border-emerald-500/30 transition cursor-pointer';
        duplicateBtn.textContent = 'Duplicate';
        duplicateBtn.addEventListener('click', async () => {
          duplicateBtn.disabled = true;
          duplicateBtn.textContent = 'Duplicating...';
          try {
            const copy = await api.duplicateQuiz(quiz.id);
            await refreshDashboard();
            showDashSuccess('Quiz copied. You can edit the new copy now.');
            builder.loadQuiz(copy);
            showView('builder');
          } catch (err) {
            showDashError(err.message || 'Failed to duplicate quiz.');
          } finally {
            duplicateBtn.disabled = false;
            duplicateBtn.textContent = 'Duplicate';
          }
        });
        actions.appendChild(duplicateBtn);
      }

      const launchBtn = document.createElement('button');
      launchBtn.type = 'button';
      launchBtn.className = 'flex-1 py-2 px-3 rounded-xl text-sm font-semibold bg-indigo-600 hover:bg-indigo-500 text-white transition cursor-pointer';
      launchBtn.textContent = 'Launch Live Session';
      launchBtn.addEventListener('click', async () => {
        launchBtn.disabled = true;
        launchBtn.textContent = 'Launching...';
        showDashError('');
        try {
          const sess = await api.launchSession(quiz.id);
          showView('host');
          hostView.connect(sess.pin, quiz.title);
        } catch (err) {
          showDashError(err.message || 'Failed to launch live session.');
        } finally {
          launchBtn.disabled = false;
          launchBtn.textContent = 'Launch Live Session';
        }
      });
      actions.appendChild(launchBtn);

      if (canEdit) {
        const deleteBtn = document.createElement('button');
        deleteBtn.type = 'button';
        deleteBtn.className = 'py-2 px-3 rounded-xl text-sm font-medium text-rose-400 hover:text-rose-300 hover:bg-rose-500/10 border border-slate-700 transition cursor-pointer';
        deleteBtn.textContent = 'Delete';
        deleteBtn.addEventListener('click', async () => {
          if (!window.confirm(`Delete quiz "${quiz.title}"?`)) return;
          try {
            await api.deleteQuiz(quiz.id);
            await refreshDashboard();
          } catch (err) {
            showDashError(err.message || 'Failed to delete quiz.');
          }
        });
        actions.appendChild(deleteBtn);
      }

      card.appendChild(actions);
      quizzesGrid.appendChild(card);
    });
  }

  function renderSessions(sessions) {
    if (sessions.length === 0) {
      sessionsTableBody.innerHTML = `
        <tr>
          <td colspan="5" class="px-4 py-8 text-center text-sm text-slate-400">
            No live sessions launched yet.
          </td>
        </tr>
      `;
      return;
    }

    sessionsTableBody.innerHTML = '';
    sessions.forEach((sess) => {
      const tr = document.createElement('tr');
      tr.className = 'border-t border-slate-800/80 hover:bg-slate-800/30';

      const started = sess.started_at ? new Date(sess.started_at).toLocaleString() : '-';
      const badgeCls = statusBadgeClass(sess.status);

      tr.innerHTML = `
        <td class="px-4 py-3 text-sm font-semibold text-white">${escapeHTML(sess.quiz_title)}</td>
        <td class="px-4 py-3 text-sm font-mono font-bold text-indigo-300 tracking-wider">${escapeHTML(sess.pin)}</td>
        <td class="px-4 py-3">
          <span class="inline-flex px-2.5 py-0.5 rounded-full text-xs font-semibold border ${badgeCls}">
            ${escapeHTML(sess.status)}
          </span>
        </td>
        <td class="px-4 py-3 text-xs text-slate-400">${escapeHTML(started)}</td>
        <td class="px-4 py-3 text-right" data-action-cell></td>
      `;

      const actionCell = tr.querySelector('[data-action-cell]');
      const btnGroup = document.createElement('div');
      btnGroup.className = 'inline-flex flex-wrap items-center justify-end gap-2';

      if (sess.status !== 'COMPLETED') {
        const rejoinBtn = document.createElement('button');
        rejoinBtn.type = 'button';
        rejoinBtn.className = 'px-3 py-1.5 rounded-lg text-xs font-semibold bg-emerald-600/20 text-emerald-300 border border-emerald-500/40 hover:bg-emerald-600/30 transition cursor-pointer';
        rejoinBtn.textContent = 'Rejoin Host';
        rejoinBtn.addEventListener('click', () => {
          showView('host');
          hostView.connect(sess.pin, sess.quiz_title);
        });
        btnGroup.appendChild(rejoinBtn);
      }

      if (sess.status === 'COMPLETED') {
        const revealBtn = document.createElement('button');
        revealBtn.type = 'button';
        revealBtn.className = 'px-3 py-1.5 rounded-lg text-xs font-semibold bg-amber-500/15 text-amber-300 border border-amber-500/30 hover:bg-amber-500/25 transition cursor-pointer';
        revealBtn.textContent = sess.answers_revealed ? 'Hide Answers' : 'Reveal Answers';
        revealBtn.addEventListener('click', async () => {
          revealBtn.disabled = true;
          try {
            await api.setSessionAnswersRevealed(sess.id, !sess.answers_revealed);
            await refreshDashboard();
          } catch (err) {
            showDashError(err.message || 'Failed to update answer visibility.');
            revealBtn.disabled = false;
          }
        });
        btnGroup.appendChild(revealBtn);

        const reviewBtn = document.createElement('button');
        reviewBtn.type = 'button';
        reviewBtn.className = 'px-3 py-1.5 rounded-lg text-xs font-semibold bg-slate-800 text-indigo-300 border border-slate-700 hover:bg-slate-700 transition cursor-pointer';
        reviewBtn.textContent = 'View Answer Key';
        reviewBtn.addEventListener('click', () => openReviewModal(sess.id, {}, `${sess.quiz_title} Answer Key`));
        btnGroup.appendChild(reviewBtn);
      }

      const csvBtn = document.createElement('button');
      csvBtn.type = 'button';
      csvBtn.className = 'px-2.5 py-1.5 rounded-lg text-xs font-semibold bg-slate-800 text-indigo-300 border border-slate-700 hover:bg-slate-700 transition cursor-pointer';
      csvBtn.textContent = 'CSV';
      csvBtn.addEventListener('click', async () => {
        csvBtn.disabled = true;
        try {
          await api.downloadSessionReport(sess.id, 'csv', `session-${sess.pin}-report.csv`);
        } catch (err) {
          showDashError(err.message || 'Failed to download CSV report.');
        } finally {
          csvBtn.disabled = false;
        }
      });
      btnGroup.appendChild(csvBtn);

      const pdfBtn = document.createElement('button');
      pdfBtn.type = 'button';
      pdfBtn.className = 'px-2.5 py-1.5 rounded-lg text-xs font-semibold bg-slate-800 text-amber-300 border border-slate-700 hover:bg-slate-700 transition cursor-pointer';
      pdfBtn.textContent = 'PDF';
      pdfBtn.addEventListener('click', async () => {
        pdfBtn.disabled = true;
        try {
          await api.downloadSessionReport(sess.id, 'pdf', `session-${sess.pin}-report.pdf`);
        } catch (err) {
          showDashError(err.message || 'Failed to download PDF report.');
        } finally {
          pdfBtn.disabled = false;
        }
      });
      btnGroup.appendChild(pdfBtn);

      actionCell.appendChild(btnGroup);

      sessionsTableBody.appendChild(tr);
    });
  }

  function logout() {
    hostView.disconnect();
    builder.reset();
    clearToken();
    currentUser = null;
    if (window.location.pathname === '/student') {
      window.history.replaceState({}, '', '/');
    }
    showView('auth');
  }

  function updateNavForUser(user) {
    userNameEl.textContent = `${user.name} (${user.email})`;
    const isStudent = user.role === 'student';
    navRoleBadge.textContent = isStudent ? 'Student' : 'Instructor';
    navRoleBadge.className = isStudent
      ? 'px-2 py-0.5 rounded-full text-[11px] font-bold uppercase tracking-wider bg-emerald-500/20 text-emerald-300 border border-emerald-500/30'
      : 'px-2 py-0.5 rounded-full text-[11px] font-bold uppercase tracking-wider bg-indigo-500/20 text-indigo-300 border border-indigo-500/30';

    if (isStudent) {
      navDashboardBtn.classList.add('hidden');
      navNewQuizBtn.classList.add('hidden');
    } else {
      navDashboardBtn.classList.remove('hidden');
      navNewQuizBtn.classList.remove('hidden');
    }
  }

  function renderStudentHistory(items) {
    const history = Array.isArray(items) ? items : [];
    const completed = history.filter((item) => item.status === 'COMPLETED' || item.status === 'ENDED');
    stuStatQuizzes.textContent = String(completed.length);
    stuStatPoints.textContent = completed.length
      ? completed.reduce((total, item) => total + (Number(item.score) || 0), 0).toLocaleString()
      : '—';
    const ranks = completed.map((item) => Number(item.rank)).filter((rank) => Number.isInteger(rank) && rank > 0);
    stuStatRank.textContent = ranks.length ? `#${Math.min(...ranks)}` : '—';

    if (history.length === 0) {
      stuHistoryList.innerHTML = `
        <div class="rounded-2xl border border-dashed border-slate-700 bg-slate-900/50 px-5 py-10 text-center">
          <p class="text-sm font-semibold text-slate-200">No quizzes taken yet</p>
          <p class="mt-1 text-sm text-slate-400">Enter a session PIN above to join your first live quiz.</p>
        </div>
      `;
      return;
    }

    stuHistoryList.innerHTML = '';
    history.forEach((item) => {
      const card = document.createElement('article');
      card.className = 'rounded-2xl border border-slate-800 bg-slate-900/80 p-4 sm:p-5 shadow-sm';
      const top = document.createElement('div');
      top.className = 'flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3';
      const titleWrap = document.createElement('div');
      titleWrap.className = 'min-w-0';
      const title = document.createElement('h3');
      title.className = 'text-base font-bold text-white break-words';
      title.textContent = item.quiz_title || 'Live Quiz';
      titleWrap.appendChild(title);
      const joined = item.joined_at ? new Date(item.joined_at).toLocaleString() : 'Date unavailable';
      const date = document.createElement('p');
      date.className = 'mt-1 text-xs text-slate-400';
      date.textContent = joined;
      titleWrap.appendChild(date);
      top.appendChild(titleWrap);

      const status = document.createElement('span');
      status.className = `inline-flex self-start px-2.5 py-1 rounded-full text-[11px] font-semibold border ${statusBadgeClass(item.status)}`;
      status.textContent = item.status || 'Unknown';
      top.appendChild(status);
      card.appendChild(top);

      const details = document.createElement('div');
      details.className = 'mt-4 flex flex-wrap items-center gap-x-5 gap-y-2 text-sm';
      const score = document.createElement('span');
      score.className = 'font-extrabold text-emerald-300';
      score.textContent = `${Number(item.score || 0).toLocaleString()} pts`;
      details.appendChild(score);
      const rank = document.createElement('span');
      rank.className = 'text-slate-300';
      rank.textContent = completed.includes(item) && Number(item.rank) > 0 ? `Rank #${Number(item.rank)}` : 'Rank —';
      details.appendChild(rank);
      const pin = document.createElement('span');
      pin.className = 'font-mono text-xs text-slate-400';
      pin.textContent = `PIN ${item.pin || '------'}`;
      details.appendChild(pin);
      card.appendChild(details);

      const actions = document.createElement('div');
      actions.className = 'mt-4 flex items-center justify-end';
      if (item.status === 'COMPLETED' && item.answers_revealed) {
        const reviewBtn = document.createElement('button');
        reviewBtn.type = 'button';
        reviewBtn.className = 'px-3.5 py-2 rounded-xl text-xs font-semibold bg-indigo-600/20 text-indigo-300 border border-indigo-500/30 hover:bg-indigo-600/30 transition cursor-pointer';
        reviewBtn.textContent = 'Review Answers';
        reviewBtn.addEventListener('click', () => openReviewModal(item.session_id, {}, `${item.quiz_title} Answer Review`, {
          quizTitle: item.quiz_title,
          studentName: currentUser && currentUser.name,
          score: item.score,
          rank: item.rank,
        }));
        actions.appendChild(reviewBtn);
      } else if (item.status === 'COMPLETED') {
        const locked = document.createElement('span');
        locked.className = 'inline-flex px-3 py-1.5 rounded-lg text-xs font-semibold bg-slate-800/60 text-slate-400 border border-slate-700/70';
        locked.textContent = 'Answers Hidden by Instructor';
        actions.appendChild(locked);
      } else {
        const pending = document.createElement('span');
        pending.className = 'text-xs text-slate-500';
        pending.textContent = 'In progress';
        actions.appendChild(pending);
      }
      card.appendChild(actions);
      stuHistoryList.appendChild(card);
    });
  }

  async function refreshStudentDashboard() {
    showStuDashError('');
    try {
      const items = await api.getStudentHistory();
      renderStudentHistory(items || []);
    } catch (err) {
      showStuDashError(err.message || 'Failed to load quiz history.');
    }
  }

  async function routeForUser(user) {
    currentUser = user;
    updateNavForUser(user);

    if (user.role === 'student') {
      if (window.location.pathname !== '/student') {
        window.history.replaceState({}, '', '/student');
      }
      showView('student');
      await refreshStudentDashboard();
      return;
    }

    if (window.location.pathname === '/student') {
      window.history.replaceState({}, '', '/');
    }
    showView('dashboard');
    await refreshDashboard();
  }

  setUnauthorizedHandler(() => {
    logout();
  });

  tabLogin.addEventListener('click', () => setAuthMode('login'));
  tabRegister.addEventListener('click', () => setAuthMode('register'));
  roleCards.forEach((card) => {
    card.addEventListener('click', () => {
      setSelectedRole(card.getAttribute('data-role-card'));
    });
  });

  authForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    showAuthError('');

    const email = authEmailInput.value.trim();
    const password = authPasswordInput.value;

    if (authMode === 'register') {
      const name = authNameInput.value.trim();
      const confirmPw = authConfirmInput.value;
      if (!name) {
        showAuthError('Full name is required.');
        return;
      }
      if (password.length < 8) {
        showAuthError('Password must be at least 8 characters long.');
        return;
      }
      if (password !== confirmPw) {
        showAuthError('Passwords do not match.');
        return;
      }
    }

    authSubmitBtn.disabled = true;
    try {
      let res;
      if (authMode === 'login') {
        res = await api.login({ email, password });
      } else {
        res = await api.register({
          name: authNameInput.value.trim(),
          email,
          password,
          role: selectedRole,
        });
      }

      setToken(res.token);
      await routeForUser(res.user);
    } catch (err) {
      showAuthError(err.message || 'Authentication failed.');
    } finally {
      authSubmitBtn.disabled = false;
    }
  });

  stuRefreshHistoryBtn.addEventListener('click', refreshStudentDashboard);

  stuDashPinInput.addEventListener('input', () => {
    stuDashPinInput.value = stuDashPinInput.value.replace(/\D/g, '').slice(0, 6);
    if (stuDashJoinError.textContent) showStuJoinError('');
  });

  reviewModalClose.addEventListener('click', () => reviewModal.classList.add('hidden'));
  reviewModal.addEventListener('click', (event) => {
    if (event.target === reviewModal) reviewModal.classList.add('hidden');
  });

  stuDashJoinForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    showStuJoinError('');
    const pin = stuDashPinInput.value.trim();
    if (!/^\d{6}$/.test(pin)) {
      showStuJoinError('Enter all 6 digits of the session PIN.');
      return;
    }
    window.location.href = `/join?pin=${encodeURIComponent(pin)}`;
  });

  window.addEventListener('focus', () => {
    if (currentUser && currentUser.role === 'student' && window.location.pathname === '/student') {
      refreshStudentDashboard();
    }
  });

  window.addEventListener('pageshow', () => {
    if (currentUser && currentUser.role === 'student' && window.location.pathname === '/student') {
      refreshStudentDashboard();
    }
  });

  navDashboardBtn.addEventListener('click', async () => {
    if (currentUser && currentUser.role === 'student') {
      showView('student');
      await refreshStudentDashboard();
      return;
    }
    builder.reset();
    showView('dashboard');
    await refreshDashboard();
  });

  const openBuilder = () => {
    if (currentUser && currentUser.role !== 'instructor') return;
    builder.reset();
    showDashSuccess('');
    showView('builder');
  };
  navNewQuizBtn.addEventListener('click', openBuilder);
  dashNewQuizBtn.addEventListener('click', openBuilder);
  navLogoutBtn.addEventListener('click', logout);

  // Auto-login verification via GET /api/auth/me
  setAuthMode('login');
  const existingToken = getToken();
  if (existingToken) {
    try {
      const me = await api.me();
      await routeForUser(me);
    } catch (_) {
      clearToken();
      showView('auth');
    }
  } else {
    showView('auth');
  }
});
