const TOKEN_KEY = 'classroom_jwt_token';

export function getToken() {
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function setToken(token) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  }
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY);
}

let onUnauthorizedHandler = null;
export function setUnauthorizedHandler(fn) {
  onUnauthorizedHandler = fn;
}

export async function apiFetch(path, options = {}) {
  const token = getToken();
  const headers = {
    ...(options.headers || {}),
  };

  if (options.body && !headers['Content-Type']) {
    headers['Content-Type'] = 'application/json';
  }
  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const res = await fetch(path, {
    ...options,
    headers,
  });

  if (res.status === 401 && !options.skipAuthRedirect) {
    clearToken();
    if (typeof onUnauthorizedHandler === 'function') {
      onUnauthorizedHandler();
    }
  }

  let data = null;
  const contentType = res.headers.get('Content-Type') || '';
  if (contentType.includes('application/json')) {
    data = await res.json();
  } else {
    const text = await res.text();
    data = text ? { message: text } : null;
  }

  if (!res.ok) {
    const msg = (data && (data.error || data.message)) || `Request failed (${res.status})`;
    const err = new Error(msg);
    err.status = res.status;
    err.data = data;
    throw err;
  }

  return data;
}

export const api = {
  register: (payload) =>
    apiFetch('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
      skipAuthRedirect: true,
    }),

  login: (payload) =>
    apiFetch('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
      skipAuthRedirect: true,
    }),

  me: () => apiFetch('/api/auth/me'),

  listQuizzes: () => apiFetch('/api/quizzes'),

  getQuiz: (id) => apiFetch(`/api/quizzes/${encodeURIComponent(id)}`),

  createQuiz: (payload) =>
    apiFetch('/api/quizzes', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  updateQuiz: (quizId, payload) =>
    apiFetch(`/api/quizzes/${encodeURIComponent(quizId)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  duplicateQuiz: (quizId) =>
    apiFetch(`/api/quizzes/${encodeURIComponent(quizId)}/duplicate`, {
      method: 'POST',
    }),

  deleteQuiz: (id) =>
    apiFetch(`/api/quizzes/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  launchSession: (quizId) =>
    apiFetch('/api/sessions', {
      method: 'POST',
      body: JSON.stringify({ quiz_id: quizId }),
    }),

  listSessions: () => apiFetch('/api/sessions'),

  getStudentHistory: () => apiFetch('/api/student/history'),

  setSessionAnswersRevealed: (sessionId, revealed = true) =>
    apiFetch(`/api/sessions/${encodeURIComponent(sessionId)}/reveal`, {
      method: 'POST',
      body: JSON.stringify({ revealed }),
    }),

  getSessionReview: (sessionId, params = {}) => {
    const query = new URLSearchParams(params).toString();
    return apiFetch(`/api/sessions/${encodeURIComponent(sessionId)}/review${query ? `?${query}` : ''}`);
  },

  getSessionStatus: (pin) =>
    apiFetch(`/api/sessions/${encodeURIComponent(pin)}`, {
      skipAuthRedirect: true,
    }),

  downloadSessionReport: async (sessionId, format, fallbackFilename) => {
    const ext = format === 'pdf' ? 'pdf' : 'csv';
    const token = getToken();
    const res = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}/report/${ext}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });

    if (res.status === 401) {
      clearToken();
      if (typeof onUnauthorizedHandler === 'function') {
        onUnauthorizedHandler();
      }
      throw new Error('Session expired. Please sign in again.');
    }

    if (!res.ok) {
      let msg = `Failed to download ${ext.toUpperCase()} report (${res.status})`;
      try {
        const data = await res.json();
        if (data && (data.error || data.message)) {
          msg = data.error || data.message;
        }
      } catch (_) {}
      throw new Error(msg);
    }

    let filename = fallbackFilename || `session-report.${ext}`;
    const disp = res.headers.get('Content-Disposition') || '';
    const match = disp.match(/filename="?([^"]+)"?/i);
    if (match && match[1]) {
      filename = match[1];
    }

    const blob = await res.blob();
    const url = window.URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.URL.revokeObjectURL(url);
  },
};
