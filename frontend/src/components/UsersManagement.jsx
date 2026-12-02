import React, { useEffect, useMemo, useState } from 'react';
import { Users, Mail, Building2, Lock, Unlock, RefreshCw, Shield, UserPlus, Search } from 'lucide-react';
import UserRolesEditor from './UserRolesEditor';
import Swal from 'sweetalert2';
import { fetchUsers, updateUserStatus, resetUserPassword, isUserBusy } from '../api';
import { useApp } from '../context/AppContext';

export function UsersManagement() {
  const { user, authToken, setCurrentPage, getViewState, updateViewState } = useApp();
  const [loading, setLoading] = useState(false);
  const [editingUser, setEditingUser] = useState(null);
  const [showRolesEditor, setShowRolesEditor] = useState(false);
  const viewState = getViewState('users');
  const { search = '', page = 1, pageSize = 20 } = viewState;
  const [response, setResponse] = useState({ data: [], page: 1, page_size: 20, total: 0, total_pages: 1 });

  useEffect(() => {
    const load = async (silent = false) => {
      try {
        if (!silent) setLoading(true);
        const result = await fetchUsers(authToken, { page, pageSize, search });
        // Handle both paginated response (with data/page/total) and legacy array response
        if (result && typeof result === 'object') {
          if (Array.isArray(result)) {
            setResponse({ data: result, page: 1, page_size: result.length, total: result.length, total_pages: 1 });
          } else {
            setResponse(result);
          }
        } else {
          setResponse({ data: [], page: 1, page_size: 20, total: 0, total_pages: 1 });
        }
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load users', err);
        if (!silent) Swal.fire({ icon: 'error', title: 'Failed to load users', text: err.message });
      } finally {
        if (!silent) setLoading(false);
      }
    };
    load();
    // Background auto-refresh every 10 seconds (silent; paused while typing)
    const interval = setInterval(() => { if (!isUserBusy()) load(true); }, 10000);
    return () => clearInterval(interval);
  }, [authToken, page, pageSize, search]);

  const canManageUsers = Array.isArray(user?.permissions)
    && user.permissions.some((p) => p === 'users.manage');

  const toggleStatus = async (targetUser) => {
    const newStatus = targetUser.status === 'Active' ? 'Blocked' : 'Active';

    const confirm = await Swal.fire({
      icon: 'question',
      title: `${newStatus === 'Active' ? 'Unblock' : 'Block'} user`,
      text: `Are you sure you want to set ${targetUser.firstName || targetUser.first_name} ${targetUser.lastName || targetUser.last_name} as ${newStatus}?`,
      showCancelButton: true,
      confirmButtonText: 'Yes, continue',
    });

    if (!confirm.isConfirmed) return;
    try {
      await updateUserStatus(targetUser.id, newStatus, authToken);
      setResponse((prev) => ({
        ...prev,
        data: prev.data.map((u) => (u.id === targetUser.id ? { ...u, status: newStatus } : u)),
      }));
      Swal.fire({
        icon: 'success',
        title: 'Status updated',
        text: `${targetUser.firstName || targetUser.first_name} ${targetUser.lastName || targetUser.last_name} is now ${newStatus}.`,
        timer: 1500,
        showConfirmButton: false,
      });
    } catch (err) {
      Swal.fire({ icon: 'error', title: 'Failed to update status', text: err.message });
    }
  };

  const resetPassword = async (targetUser) => {
    const confirm = await Swal.fire({
      icon: 'warning',
      title: 'Reset password',
      text: `Reset password for ${targetUser.email}?`,
      showCancelButton: true,
      confirmButtonText: 'Yes, reset',
    });

    if (!confirm.isConfirmed) return;
    try {
      const res = await resetUserPassword(targetUser.id, authToken);
      Swal.fire({
        icon: 'success',
        title: 'Password reset',
        text:
          res?.temporary_password
            ? `Temporary password: ${res.temporary_password}`
            : 'Password has been reset.',
      });
    } catch (err) {
      Swal.fire({ icon: 'error', title: 'Failed to reset password', text: err.message });
    }
  };

  const statusBadge = (status) => {
    if (status === 'Active')
      return 'bg-green-100 text-green-700';
    if (status === 'Blocked')
      return 'bg-red-100 text-red-700';
    return 'bg-gray-100 text-gray-700';
  };

  const filteredUsers = response.data || [];
  const totalPages = response.total_pages || 1;

  if (!canManageUsers) {
    return (
      <div className="p-6 bg-white dark:bg-gray-800 rounded-lg shadow">
        <h1 className="text-2xl font-bold text-gray-800 dark:text-gray-100 mb-2">Users Management</h1>
        <p className="text-sm text-gray-600 dark:text-gray-300">
          You do not have permission to view or manage users.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <Users className="w-8 h-8 text-indigo-600" />
          <div>
            <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Users Management</h1>
            <p className="text-gray-600 dark:text-gray-400 text-sm">
              View and manage CRDB Direct Debit users.
            </p>
          </div>
        </div>
        <div className="flex items-center gap-3">
          <div className="relative">
            <Search className="w-4 h-4 absolute left-3 top-2.5 text-gray-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => updateViewState('users', { search: e.target.value })}
              autoComplete="off"
              spellCheck="false"
              onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
              placeholder="Search name, email, branch"
              className="pl-9 pr-3 py-2 text-sm border rounded-lg dark:bg-gray-800 dark:border-gray-700"
            />
          </div>
        <button
          type="button"
          onClick={() => setCurrentPage('userRegistration')}
          className="inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold hover:bg-indigo-700"
        >
          <UserPlus className="w-4 h-4" />
          New User
        </button>        </div>      </div>

      <div className="bg-white dark:bg-gray-800 rounded-lg shadow overflow-x-auto">
        <table className="w-full min-w-[900px]">
          <thead className="bg-gray-50 dark:bg-gray-700">
            <tr>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                User
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Branch(es)
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Status
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Created
              </th>
              <th className="px-6 py-3 text-right text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Actions
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-200 dark:divide-gray-700">
            {loading && (
              <tr>
                <td colSpan={6} className="px-6 py-4 text-center text-sm text-gray-500">
                  Loading users...
                </td>
              </tr>
            )}
            {!loading && filteredUsers.length === 0 && (
              <tr>
                <td colSpan={6} className="px-6 py-4 text-center text-sm text-gray-500">
                  No users found.
                </td>
              </tr>
            )}
            {!loading &&
              filteredUsers.map((u) => {
                // Parse branch_ids from users table
                const branchIdsStr = u.branch_id || u.branch || '';
                const branchIds = branchIdsStr
                  .split(',')
                  .map((id) => id.trim())
                  .filter(Boolean);
                
                return (
                  <tr key={u.id}>
                    <td className="px-6 py-4 text-sm">
                      <div className="flex flex-col gap-0.5">
                        <span className="font-semibold text-gray-900 dark:text-gray-100">
                          {(u.firstName || u.first_name || '').trim()} {(u.lastName || u.last_name || '').trim()}
                        </span>
                        <span className="inline-flex items-center gap-1 text-xs text-gray-600 dark:text-gray-300">
                          <Mail className="w-3 h-3" />
                          {u.email}
                        </span>
                      </div>
                    </td>
                    <td className="px-6 py-4 text-sm">
                      <span className="inline-flex items-center gap-1 text-gray-700 dark:text-gray-200">
                        <Building2 className="w-3 h-3" />
                        {branchIds.length > 1 ? `${branchIds.length} branches` : u.branch_name || u.branch || 'N/A'}
                      </span>
                    </td>
                    <td className="px-6 py-4 text-sm">
                      <span
                        className={`px-3 py-1 rounded-full text-xs font-semibold ${statusBadge(
                          u.status
                        )}`}
                      >
                        {u.status}
                      </span>
                    </td>
                    <td className="px-6 py-4 text-xs text-gray-600 dark:text-gray-300">
                      <div>{u.createdAt || u.created_at}</div>
                      <div className="text-[11px] text-gray-500">by {u.createdBy || u.created_by}</div>
                    </td>
                    <td className="px-6 py-4 text-right text-sm">
                      <div className="inline-flex gap-2">
                        <button
                          type="button"
                          onClick={() => toggleStatus(u)}
                          className="px-3 py-1 rounded-lg border text-xs flex items-center gap-1 dark:border-gray-600 hover:bg-gray-50 dark:hover:bg-gray-700"
                        >
                          {u.status === 'Active' ? (
                            <>
                              <Lock className="w-3 h-3" /> Block
                            </>
                          ) : (
                            <>
                              <Unlock className="w-3 h-3" /> Unblock
                            </>
                          )}
                        </button>
                        <button
                          type="button"
                          onClick={() => resetPassword(u)}
                          className="px-3 py-1 rounded-lg border text-xs flex items-center gap-1 dark:border-gray-600 hover:bg-gray-50 dark:hover:bg-gray-700"
                        >
                          <RefreshCw className="w-3 h-3" /> Reset
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setCurrentPage('userRegistration', { editUser: u });
                          }}
                          className="px-3 py-1 rounded-lg border text-xs flex items-center gap-1 dark:border-gray-600 bg-indigo-50 dark:bg-indigo-900/20 hover:bg-indigo-100 dark:hover:bg-indigo-900/30"
                        >
                          <Shield className="w-3 h-3" /> Edit
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
        </table>
      </div>

      <div className="flex items-center justify-between py-4">
        <div className="text-sm text-gray-600 dark:text-gray-400">
          {response.total > 0 ? (
            <>
              Showing {(page - 1) * pageSize + 1} to {Math.min(page * pageSize, response.total)} of {response.total} users
            </>
          ) : (
            'No users'
          )}
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => updateViewState('users', { page: page - 1 })}
            className="px-3 py-2 text-sm font-medium border rounded-lg disabled:opacity-50 disabled:cursor-not-allowed dark:border-gray-600"
          >
            Previous
          </button>
          <span className="text-sm font-medium text-gray-700 dark:text-gray-300">
            Page {page} of {totalPages}
          </span>
          <button
            type="button"
            disabled={page >= totalPages}
            onClick={() => updateViewState('users', { page: page + 1 })}
            className="px-3 py-2 text-sm font-medium border rounded-lg disabled:opacity-50 disabled:cursor-not-allowed dark:border-gray-600"
          >
            Next
          </button>
        </div>
      </div>

      {showRolesEditor && editingUser && (
        <UserRolesEditor
          userId={editingUser.id}
          userName={`${editingUser.first_name || editingUser.firstName} ${editingUser.last_name || editingUser.lastName}`}
          onClose={() => {
            setShowRolesEditor(false);
            setEditingUser(null);
          }}
          onSaved={() => {
            setShowRolesEditor(false);
            setEditingUser(null);
          }}
        />
      )}
    </div>
  );
}
