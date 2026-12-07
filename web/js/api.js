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

  getSessionStatus: (pin) =>
    apiFetch(`/api/sessions/${encodeURIComponent(pin)}`, {
      skipAuthRedirect: true,
    }),
};
