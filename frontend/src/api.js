// Base URL for backend API.
// In production, prefer setting VITE_API_BASE_URL to your real backend URL.
// Fallback is same-origin (""), so requests go to /api/... via nginx.

export const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '';

// Returns true when the user is actively interacting with an input control.
// Background auto-refresh pollers use this to skip a tick so they never
// re-render a list under the user's cursor or interrupt typing.
export function isUserBusy() {
  if (typeof document === 'undefined') return false;
  const el = document.activeElement;
  if (!el) return false;
  const tag = el.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true;
  if (el.isContentEditable) return true;
  return false;
}

function getAuthHeaders(authToken) {
  const headers = { 'Content-Type': 'application/json' };
  if (authToken) {
    headers['Authorization'] = `Bearer ${authToken}`;
  }
  return headers;
}

function normalizeErrorPayload(payload) {
  if (!payload) return null;
  if (typeof payload === 'object') return payload;
  if (typeof payload !== 'string') return null;

  try {
    return JSON.parse(payload);
  } catch (_err) {
    return null;
  }
}

function getMessageFromPayload(payload) {
  if (!payload) return '';

  if (typeof payload === 'string') {
    const trimmed = payload.trim();
    if (!trimmed) return '';

    const normalized = normalizeErrorPayload(trimmed);
    if (normalized) return getMessageFromPayload(normalized);
    return trimmed;
  }

  if (typeof payload !== 'object') return '';

  if (typeof payload.error === 'string' && payload.error.trim()) {
    return payload.error.trim();
  }

  if (typeof payload.message === 'string' && payload.message.trim()) {
    return payload.message.trim();
  }

  const header = payload.ResponseHeader;
  if (header && typeof header === 'object') {
    const errorMessage = typeof header.ErrorMessage === 'string' ? header.ErrorMessage.trim() : '';
    const statusDesc = typeof header.StatusDesc === 'string' ? header.StatusDesc.trim() : '';
    const errorCode = typeof header.ErrorCode === 'string' ? header.ErrorCode.trim() : '';

    const parts = [];
    if (errorMessage) parts.push(errorMessage);
    if (statusDesc && statusDesc.toLowerCase() !== errorMessage.toLowerCase()) {
      parts.push(statusDesc);
    }

    if (parts.length > 0) {
      return errorCode ? `${parts.join(' - ')} (${errorCode})` : parts.join(' - ');
    }
  }

  return '';
}

export function formatApiErrorMessage(error, fallbackMessage = 'Request failed. Please try again.') {
  if (!error) return fallbackMessage;

  if (typeof error === 'string' && error.trim()) {
    return error.trim();
  }

  if (error.payload) {
    const payloadMessage = getMessageFromPayload(error.payload);
    if (payloadMessage) return payloadMessage;
  }

  if (typeof error.message === 'string' && error.message.trim()) {
    return error.message.trim();
  }

  return fallbackMessage;
}

async function handleResponse(response, { autoLogout = true } = {}) {
  if (!response.ok) {
    // Auto-logout on 401 so UI returns to login screen
    if (response.status === 401 && autoLogout) {
      localStorage.removeItem('authToken');
      localStorage.removeItem('authUser');
      localStorage.removeItem('currentPage');
      window.location.href = '/';
      throw new Error('Session expired. Please login again.');
    }
    const text = await response.text();
    const payload = normalizeErrorPayload(text) || text;
    const extractedMessage = getMessageFromPayload(payload);
    const message = extractedMessage || `Request failed with status ${response.status}`;

    const err = new Error(message);
    err.status = response.status;
    err.payload = payload;
    throw err;
  }
  const contentType = response.headers.get('content-type') || '';
  if (contentType.includes('application/json')) {
    return response.json();
  }
  return null;
}

export async function apiLogin(email, password) {
  const res = await fetch(`${API_BASE_URL}/api/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  });
  return handleResponse(res);
}

export async function apiLogout(token) {
  if (!token) return;
  try {
    await fetch(`${API_BASE_URL}/api/auth/logout`, {
      method: 'POST',
      headers: getAuthHeaders(token),
      keepalive: true,
    });
  } catch {
    // Local logout proceeds even when the server cannot be reached.
  }
}

export async function fetchCustomers(authToken, { page, pageSize, search, branchId, createdFrom, createdTo } = {}) {
  const params = new URLSearchParams();
  if (page) params.append('page', page);
  if (pageSize) params.append('page_size', pageSize);
  if (search) params.append('search', search);
  if (branchId) params.append('branch_id', branchId);
  if (createdFrom) params.append('created_from', createdFrom);
  if (createdTo) params.append('created_to', createdTo);
  const url = `${API_BASE_URL}/api/customers${params.toString() ? '?' + params.toString() : ''}`;
  const res = await fetch(url, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function createCustomer(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/customers`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function updateCustomer(customerId, payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/customers/${customerId}`, {
    method: 'PUT',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function fetchAccountDetails(accountNumber, authToken) {
  const encoded = encodeURIComponent(accountNumber);
  const res = await fetch(`${API_BASE_URL}/api/crdb/account-details/${encoded}`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchBranches(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/branches`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function createBranch(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/branches`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function fetchMandates(authToken, options) {
  const res = await fetch(`${API_BASE_URL}/api/mandates`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res, options);
}

export async function fetchPayments(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/payments`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchMonthlyCollection(authToken, { from, to } = {}) {
  const params = new URLSearchParams();
  if (from) params.append('from', from);
  if (to) params.append('to', to);
  const qs = params.toString();
  const url = `${API_BASE_URL}/api/reports/monthly-collection${qs ? `?${qs}` : ''}`;
  const res = await fetch(url, { headers: getAuthHeaders(authToken) });
  return handleResponse(res);
}

export async function fetchCollectionReport(authToken, report, { month, asOf, signal } = {}) {
  const params = new URLSearchParams();
  if (month) params.set('month', month);
  if (asOf) params.set('as_of', asOf);
  const res = await fetch(`${API_BASE_URL}/api/reports/${report}?${params}`, {
    headers: getAuthHeaders(authToken), signal,
  });
  return handleResponse(res);
}

export async function createMandate(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/mandates`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function liquidateMandate(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/mandates/liquidate`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function restructureMandate(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/mandates/restructure`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function lookupMandateStatuses(requestIds, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/mandates/status-lookup`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify({ request_ids: requestIds }),
  });
  return handleResponse(res);
}

// Users management APIs
export async function fetchUsers(authToken, { page, pageSize, search } = {}) {
  const params = new URLSearchParams();
  if (page) params.append('page', page);
  if (pageSize) params.append('page_size', pageSize);
  if (search) params.append('search', search);
  const url = `${API_BASE_URL}/api/users${params.toString() ? '?' + params.toString() : ''}`;
  const res = await fetch(url, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function createUser(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/users`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function updateUser(id, payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/users/${id}`, {
    method: 'PATCH',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function updateUserStatus(id, status, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/users/${id}/status`, {
    method: 'PATCH',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify({ status }),
  });
  return handleResponse(res);
}

export async function resetUserPassword(id, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/users/${id}/reset-password`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function updateUserPermissions(id, permissions, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/users/${id}/permissions`, {
    method: 'PATCH',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify({ permissions }),
  });
  return handleResponse(res);
}

export async function changePassword(currentPassword, newPassword, token) {
  const res = await fetch(`${API_BASE_URL}/api/auth/change-password`, {
    method: 'POST',
    headers: getAuthHeaders(token),
    body: JSON.stringify({
      current_password: currentPassword,
      new_password: newPassword,
    }),
  });
  return handleResponse(res);
}

export async function fetchSystemStatus(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/status`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchServiceStatus(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/service-status`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchIpsecStatus(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/ipsec-status`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function restartBackend(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/backend-restart`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function restartIpsec(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/ipsec-restart`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function updateIpsecTunnel(payload, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/ipsec-tunnel/update`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify(payload),
  });
  return handleResponse(res);
}

export async function deployBackend(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/deploy-backend`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function deployFrontend(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/deploy-frontend`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function runTerminalCommand(command, authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/terminal`, {
    method: 'POST',
    headers: getAuthHeaders(authToken),
    body: JSON.stringify({ command }),
  });
  return handleResponse(res);
}

export async function fetchIpsecTunnels(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/ipsec-tunnels`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchIpsecTunnelLogs(name, authToken) {
  const params = new URLSearchParams({ name });
  const res = await fetch(`${API_BASE_URL}/api/system/ipsec-tunnel-logs?${params.toString()}`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchCrdbCalls(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/crdb-calls`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}

export async function fetchRecentCrdbCallbacks(authToken) {
  const res = await fetch(`${API_BASE_URL}/api/system/crdb-calls`, {
    headers: getAuthHeaders(authToken),
  });
  return handleResponse(res);
}
