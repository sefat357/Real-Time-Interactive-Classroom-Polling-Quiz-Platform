import { api, getToken, setToken, clearToken, setUnauthorizedHandler } from './api.js';
import { initQuizBuilder } from './quiz-builder.js';
import { initHostView } from './host.js';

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
    default:
      return 'bg-slate-700/60 text-slate-300 border-slate-600';
  }
}

document.addEventListener('DOMContentLoaded', async () => {
  const navBar = document.getElementById('top-nav');
  const userNameEl = document.getElementById('nav-user-name');
  const navDashboardBtn = document.getElementById('nav-dashboard-btn');
  const navNewQuizBtn = document.getElementById('nav-new-quiz-btn');
  const navLogoutBtn = document.getElementById('nav-logout-btn');

  const views = {
    auth: document.getElementById('auth-view'),
    dashboard: document.getElementById('dashboard-view'),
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
  const authSubmitBtn = document.getElementById('auth-submit-btn');
  const authError = document.getElementById('auth-error');

  // Dashboard elements
  const dashError = document.getElementById('dash-error');
  const dashNewQuizBtn = document.getElementById('dash-new-quiz-btn');
  const quizzesGrid = document.getElementById('quizzes-grid');
  const sessionsTableBody = document.getElementById('sessions-table-body');
  const statQuizzes = document.getElementById('stat-quizzes');
  const statSessions = document.getElementById('stat-sessions');
  const statActive = document.getElementById('stat-active');

  let authMode = 'login';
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

  function showDashError(msg) {
    if (!msg) {
      dashError.classList.add('hidden');
      dashError.textContent = '';
      return;
    }
    dashError.textContent = msg;
    dashError.classList.remove('hidden');
  }

  function setAuthMode(mode) {
    authMode = mode;
    authError.classList.add('hidden');
    if (mode === 'login') {
      tabLogin.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg bg-indigo-600 text-white shadow';
      tabRegister.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg text-slate-300 hover:text-white';
      authNameGroup.classList.add('hidden');
      authNameInput.required = false;
      authSubmitBtn.textContent = 'Sign In';
    } else {
      tabRegister.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg bg-indigo-600 text-white shadow';
      tabLogin.className = 'flex-1 py-2.5 text-sm font-semibold rounded-lg text-slate-300 hover:text-white';
      authNameGroup.classList.remove('hidden');
      authNameInput.required = true;
      authSubmitBtn.textContent = 'Create Instructor Account';
    }
  }

  const hostView = initHostView({
    onExit: async () => {
      showView('dashboard');
      await refreshDashboard();
    },
  });

  const builder = initQuizBuilder({
    onSaved: async () => {
      showView('dashboard');
      await refreshDashboard();
    },
    onCancel: () => {
      showView('dashboard');
    },
  });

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
        <p class="text-sm text-slate-400 line-clamp-2">${escapeHTML(quiz.description || 'No description')}</p>
      `;
      card.appendChild(body);

      const actions = document.createElement('div');
      actions.className = 'flex items-center gap-2 pt-2 border-t border-slate-800';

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
      if (sess.status !== 'COMPLETED') {
        const rejoinBtn = document.createElement('button');
        rejoinBtn.type = 'button';
        rejoinBtn.className = 'px-3 py-1.5 rounded-lg text-xs font-semibold bg-emerald-600/20 text-emerald-300 border border-emerald-500/40 hover:bg-emerald-600/30 transition cursor-pointer';
        rejoinBtn.textContent = 'Rejoin Host';
        rejoinBtn.addEventListener('click', () => {
          showView('host');
          hostView.connect(sess.pin, sess.quiz_title);
        });
        actionCell.appendChild(rejoinBtn);
      } else {
        actionCell.innerHTML = '<span class="text-xs text-slate-500">Completed</span>';
      }

      sessionsTableBody.appendChild(tr);
    });
  }

  function logout() {
    hostView.disconnect();
    clearToken();
    currentUser = null;
    showView('auth');
  }

  setUnauthorizedHandler(() => {
    logout();
  });

  tabLogin.addEventListener('click', () => setAuthMode('login'));
  tabRegister.addEventListener('click', () => setAuthMode('register'));

  authForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    authError.classList.add('hidden');
    authSubmitBtn.disabled = true;

    try {
      let res;
      if (authMode === 'login') {
        res = await api.login({
          email: authEmailInput.value.trim(),
          password: authPasswordInput.value,
        });
      } else {
        res = await api.register({
          name: authNameInput.value.trim(),
          email: authEmailInput.value.trim(),
          password: authPasswordInput.value,
        });
      }

      setToken(res.token);
      currentUser = res.user;
      userNameEl.textContent = `${currentUser.name} (${currentUser.email})`;
      showView('dashboard');
      await refreshDashboard();
    } catch (err) {
      authError.textContent = err.message || 'Authentication failed.';
      authError.classList.remove('hidden');
    } finally {
      authSubmitBtn.disabled = false;
    }
  });

  navDashboardBtn.addEventListener('click', async () => {
    showView('dashboard');
    await refreshDashboard();
  });

  const openBuilder = () => {
    builder.reset();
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
      currentUser = await api.me();
      userNameEl.textContent = `${currentUser.name} (${currentUser.email})`;
      showView('dashboard');
      await refreshDashboard();
    } catch (_) {
      clearToken();
      showView('auth');
    }
  } else {
    showView('auth');
  }
});
