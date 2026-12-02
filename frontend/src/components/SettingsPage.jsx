import React, { useState } from 'react';
import { Sun, Moon, User as UserIcon, Lock } from 'lucide-react';
import Swal from 'sweetalert2';
import { useApp } from '../context/AppContext';
import { changePassword } from '../api';

export function SettingsPage() {
  const { theme, toggleTheme, user } = useApp();
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [loading, setLoading] = useState(false);

  const handleChangePassword = async (e) => {
    e.preventDefault();

    if (!currentPassword || !newPassword || !confirmPassword) {
      Swal.fire({
        icon: 'warning',
        title: 'Missing information',
        text: 'Please fill out all password fields.',
      });
      return;
    }

    if (newPassword !== confirmPassword) {
      Swal.fire({
        icon: 'error',
        title: 'Password mismatch',
        text: 'New password and confirmation do not match.',
      });
      return;
    }

    setLoading(true);
    try {
      await changePassword(currentPassword, newPassword, user?.token);
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      Swal.fire({
        icon: 'success',
        title: 'Password changed',
        text: 'Your password has been updated.',
      });
    } catch (err) {
      Swal.fire({
        icon: 'error',
        title: 'Change failed',
        text: err.message || 'Unable to change password.',
      });
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-8 w-full">
      <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Settings</h1>

      {/* Profile summary */}
      <section className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 flex items-start gap-4">
        <div className="w-12 h-12 rounded-full bg-indigo-600 flex items-center justify-center text-white text-xl font-semibold">
          {user?.name?.[0] || 'U'}
        </div>
        <div className="flex-1">
          <h2 className="font-semibold text-gray-900 dark:text-gray-100 flex items-center gap-2">
            <UserIcon className="w-4 h-4" />
            Profile
          </h2>
          <p className="text-sm text-gray-700 dark:text-gray-300 mt-1">{user?.name || 'Current User'}</p>
          <p className="text-xs text-gray-500 dark:text-gray-400">{user?.email}</p>
        </div>
        <button
          type="button"
          onClick={toggleTheme}
          className="px-3 py-2 rounded-lg bg-gray-800 text-white text-xs flex items-center gap-2"
        >
          {theme === 'dark' ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
          {theme === 'dark' ? 'Light mode' : 'Dark mode'}
        </button>
      </section>

      {/* Change password form */}
      <section className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 space-y-4">
        <div className="flex items-center gap-2 mb-2">
          <Lock className="w-4 h-4 text-indigo-600" />
          <h2 className="font-semibold text-gray-900 dark:text-gray-100">Change Password</h2>
        </div>
        <p className="text-xs text-gray-600 dark:text-gray-400 mb-2">
          Update your password regularly to keep your profile secure.
        </p>
        <form onSubmit={handleChangePassword} autoComplete="off" className="space-y-4 max-w-md">
          <div>
            <label
              htmlFor="current_password"
              className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1"
            >
              Current Password
            </label>
            <input
              id="current_password"
              name="current_password"
              type="password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              autoComplete="off"
              spellCheck="false"
              data-lpignore="true"
              data-form-type="other"
              onMouseDown={(e) => {
                e.preventDefault();
                e.target.blur();
                setTimeout(() => e.target.focus(), 0);
              }}
              className="w-full px-3 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <div>
            <label
              htmlFor="new_password"
              className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1"
            >
              New Password
            </label>
            <input
              id="new_password"
              name="new_password"
              type="password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              autoComplete="off"
              spellCheck="false"
              data-lpignore="true"
              data-form-type="other"
              onMouseDown={(e) => {
                e.preventDefault();
                e.target.blur();
                setTimeout(() => e.target.focus(), 0);
              }}
              className="w-full px-3 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <div>
            <label
              htmlFor="confirm_password"
              className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1"
            >
              Confirm New Password
            </label>
            <input
              id="confirm_password"
              name="confirm_password"
              type="password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              autoComplete="off"
              spellCheck="false"
              data-lpignore="true"
              data-form-type="other"
              onMouseDown={(e) => {
                e.preventDefault();
                e.target.blur();
                setTimeout(() => e.target.focus(), 0);
              }}
              className="w-full px-3 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold disabled:opacity-60 disabled:cursor-not-allowed"
          >
            {loading ? 'Updating...' : 'Update Password'}
          </button>
        </form>
      </section>
    </div>
  );
}

