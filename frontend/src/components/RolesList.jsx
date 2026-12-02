import React, { useState, useEffect } from 'react';
import { Shield, Edit, Trash2, Plus, AlertCircle } from 'lucide-react';
import Swal from 'sweetalert2';
import { API_BASE_URL, isUserBusy } from '../api';
import { useApp } from '../context/AppContext';

export default function RolesList() {
  const { authToken, setCurrentPage } = useApp();
  const [roles, setRoles] = useState([]);
  const [permissions, setPermissions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [selectedRole, setSelectedRole] = useState(null);
  const [editingPermissions, setEditingPermissions] = useState(false);
  const [selectedPermissions, setSelectedPermissions] = useState([]);
  const [viewMode, setViewMode] = useState('list'); // 'list', 'create', 'edit'
  const [newRole, setNewRole] = useState({ name: '', description: '', can_have_multiple_branches: false });
  const [newRolePermissions, setNewRolePermissions] = useState([]);
  const [editRole, setEditRole] = useState({ name: '', description: '', can_have_multiple_branches: false });

  const getErrorMessage = async (res, fallback) => {
    try {
      const raw = await res.text();
      if (!raw) return fallback;
      try {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed.message === 'string' && parsed.message.trim()) {
          return parsed.message.trim();
        }
      } catch (_err) {
        // Non-JSON responses are valid for some backend errors.
      }
      return raw.trim() || fallback;
    } catch (_err) {
      return fallback;
    }
  };

  useEffect(() => {
    fetchRoles();
    fetchPermissions();
    // Background auto-refresh of roles every 10 seconds (paused while typing)
    const interval = setInterval(() => {
      if (viewMode === 'list' && !isUserBusy()) fetchRoles();
    }, 10000);
    return () => clearInterval(interval);
  }, [viewMode]);

  useEffect(() => {
    if (selectedRole) {
      setEditRole({
        name: selectedRole.role.name || '',
        description: selectedRole.role.description || '',
        can_have_multiple_branches: selectedRole.role.can_have_multiple_branches || false
      });
    }
  }, [selectedRole]);

  const fetchRoles = async () => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/roles`, {
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (res.ok) {
        const data = await res.json();
        setRoles(data || []);
      } else {
        setError('Failed to fetch roles');
      }
    } catch (err) {
      setError('Error: ' + err.message);
    } finally {
      setLoading(false);
    }
  };

  const fetchPermissions = async () => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/permissions`, {
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (res.ok) {
        const data = await res.json();
        setPermissions(data || []);
      }
    } catch (err) {
      console.error('Error fetching permissions:', err);
    }
  };

  const fetchRoleDetails = async (roleId) => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/roles/${roleId}/permissions`, {
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (res.ok) {
        const data = await res.json();
        setSelectedRole(data);
        setSelectedPermissions(data.permissions.map(p => p.id));
        setEditingPermissions(false);
      }
    } catch (err) {
      setError('Error: ' + err.message);
    }
  };

  const createRole = async () => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/roles`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${authToken}`
        },
        body: JSON.stringify({ ...newRole, permission_ids: newRolePermissions })
      });
      if (res.ok) {
        setNewRole({ name: '', description: '', can_have_multiple_branches: false });
        setNewRolePermissions([]);
        setViewMode('list');
        fetchRoles();
        setError('');
      } else {
        const message = await getErrorMessage(res, 'Failed to create role');
        setError(message);
      }
    } catch (err) {
      setError('Error: ' + err.message);
    }
  };

  const updateRole = async () => {
    if (!selectedRole) return;
    if (selectedRole.role?.is_system) {
      setError('Cannot modify system roles.');
      return;
    }
    try {
      const res = await fetch(`${API_BASE_URL}/api/roles/${selectedRole.role.id}`, {
        method: 'PATCH',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${authToken}`
        },
        body: JSON.stringify(editRole)
      });
      if (res.ok) {
        await fetchRoles();
        await fetchRoleDetails(selectedRole.role.id);
        setError('');
      } else {
        const message = await getErrorMessage(res, 'Failed to update role');
        setError(message);
      }
    } catch (err) {
      setError('Error: ' + err.message);
    }
  };

  const updateRolePermissions = async () => {
    if (!selectedRole) return;
    if (selectedRole.role?.is_system) {
      setError('Cannot modify system roles.');
      return;
    }
    try {
      const res = await fetch(`${API_BASE_URL}/api/roles/${selectedRole.role.id}/permissions`, {
        method: 'PATCH',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${authToken}`
        },
        body: JSON.stringify({ permission_ids: selectedPermissions })
      });
      if (res.ok) {
        setEditingPermissions(false);
        fetchRoleDetails(selectedRole.role.id);
        fetchRoles();
        setError('');
      } else {
        const message = await getErrorMessage(res, 'Failed to update permissions');
        setError(message);
      }
    } catch (err) {
      setError('Error: ' + err.message);
    }
  };

  const deleteRole = async (roleId) => {
    if (selectedRole?.role?.is_system) {
      setError('Cannot delete system roles.');
      await Swal.fire('Not allowed', 'System roles cannot be deleted.', 'warning');
      return;
    }

    const result = await Swal.fire({
      title: 'Delete Role?',
      text: 'This action cannot be undone.',
      icon: 'warning',
      showCancelButton: true,
      confirmButtonColor: '#ef4444',
      cancelButtonColor: '#6b7280',
      confirmButtonText: 'Delete',
      cancelButtonText: 'Cancel'
    });

    if (!result.isConfirmed) return;

    try {
      const res = await fetch(`${API_BASE_URL}/api/roles/${roleId}`, {
        method: 'DELETE',
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (res.ok) {
        fetchRoles();
        setSelectedRole(null);
        Swal.fire('Deleted!', 'Role has been deleted.', 'success');
        setError('');
      } else {
        const message = await getErrorMessage(res, 'Failed to delete role');
        setError(message);
        Swal.fire('Error', message, 'error');
      }
    } catch (err) {
      setError('Error: ' + err.message);
      Swal.fire('Error', err.message, 'error');
    }
  };

  const groupPermissionsByResource = () => {
    const grouped = {};
    permissions.forEach(perm => {
      if (!grouped[perm.resource]) grouped[perm.resource] = [];
      grouped[perm.resource].push(perm);
    });
    return grouped;
  };

  if (loading) {
    return <div className="text-gray-600 dark:text-gray-300">Loading roles...</div>;
  }

  // Create Role View
  if (viewMode === 'create') {
    return (
      <div className="space-y-6">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="text-2xl font-bold text-gray-900 dark:text-white">Create New Role</h1>
            <p className="text-sm text-gray-600 dark:text-gray-400 mt-1">Define a new role and assign permissions</p>
          </div>
          <button
            onClick={() => {
              setViewMode('list');
              setNewRole({ name: '', description: '', can_have_multiple_branches: false });
              setNewRolePermissions([]);
            }}
            className="px-4 py-2 border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Cancel
          </button>
        </div>

        {error && (
          <div className="flex items-center gap-2 text-sm text-red-700 bg-red-50 border border-red-200 rounded-lg p-3">
            <AlertCircle className="w-4 h-4" />
            <span>{error}</span>
          </div>
        )}

        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 space-y-4">
          <div className="grid md:grid-cols-2 gap-4">
            <div className="space-y-2">
              <label htmlFor="role_name" className="block text-sm font-medium text-gray-700 dark:text-gray-300">Role Name</label>
              <input
                id="role_name"
                name="role_name"
                type="text"
                value={newRole.name}
                onChange={(e) => setNewRole({ ...newRole, name: e.target.value })}
                autoComplete="off"
                spellCheck="false"
                onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
                placeholder="e.g., Custom Manager"
              />
            </div>
            <div className="space-y-2">
              <label htmlFor="role_description" className="block text-sm font-medium text-gray-700 dark:text-gray-300">Description</label>
              <textarea
                id="role_description"
                name="role_description"
                value={newRole.description}
                onChange={(e) => setNewRole({ ...newRole, description: e.target.value })}
                className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
                rows="2"
                placeholder="Describe this role's purpose..."
              />
            </div>
            <div className="md:col-span-2">
              <label className="flex items-center gap-2 p-3 border border-gray-200 dark:border-gray-700 rounded-lg bg-blue-50 dark:bg-blue-900/20 cursor-pointer hover:bg-blue-100 dark:hover:bg-blue-900/30">
                <input
                  id="new_role_multiple_branches"
                  name="new_role_multiple_branches"
                  type="checkbox"
                  checked={newRole.can_have_multiple_branches}
                  onChange={(e) => setNewRole({ ...newRole, can_have_multiple_branches: e.target.checked })}
                  className="w-4 h-4"
                />
                <div>
                  <div className="text-sm font-medium text-gray-900 dark:text-white">Can Have Multiple Branch Assignment</div>
                  <div className="text-xs text-gray-600 dark:text-gray-400">Users with this role can be assigned to multiple branches</div>
                </div>
              </label>
            </div>
            <div className="md:col-span-2 space-y-3">
              <div className="text-sm font-medium text-gray-700 dark:text-gray-300">Assign Permissions</div>
              {Object.entries(groupPermissionsByResource()).map(([resource, perms]) => (
                <div key={resource} className="border border-gray-200 dark:border-gray-700 rounded-lg p-3">
                  <h4 className="font-medium text-gray-900 dark:text-white mb-2 capitalize">{resource}</h4>
                  <div className="space-y-2">
                    {perms.map(perm => {
                      const checkboxId = `new-perm-${resource}-${perm.id}`;
                      return (
                        <label key={perm.id} htmlFor={checkboxId} className="flex items-start gap-2 cursor-pointer">
                          <input
                            id={checkboxId}
                            type="checkbox"
                            checked={newRolePermissions.includes(perm.id)}
                            onChange={(e) => {
                              if (e.target.checked) {
                                setNewRolePermissions([...newRolePermissions, perm.id]);
                              } else {
                                setNewRolePermissions(newRolePermissions.filter(id => id !== perm.id));
                              }
                            }}
                            className="mt-1"
                          />
                          <div>
                            <div className="text-sm font-medium text-gray-900 dark:text-white">{perm.name}</div>
                            <div className="text-xs text-gray-500 dark:text-gray-400">{perm.description}</div>
                          </div>
                        </label>
                      );
                    })}
                  </div>
                </div>
              ))}
            </div>
          </div>
          <div className="flex gap-2">
            <button
              onClick={createRole}
              disabled={!newRole.name.trim()}
              className="px-4 py-2 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              Create Role
            </button>
            <button
              onClick={() => {
                setNewRole({ name: '', description: '' });
                setNewRolePermissions([]);
              }}
              className="px-4 py-2 border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700"
            >
              Reset
            </button>
          </div>
        </div>
      </div>
    );
  }

  // List View
  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-gray-900 dark:text-white">Roles & Permissions</h1>
          <p className="text-sm text-gray-600 dark:text-gray-400 mt-1">Manage system roles and their permissions</p>
        </div>
        <button
          onClick={() => setViewMode('create')}
          className="inline-flex items-center gap-2 px-4 py-2 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 shadow-sm"
        >
          <Plus className="w-4 h-4" />
          Create Role
        </button>
      </div>

      {error && (
        <div className="flex items-center gap-2 text-sm text-red-700 bg-red-50 border border-red-200 rounded-lg p-3">
          <AlertCircle className="w-4 h-4" />
          <span>{error}</span>
        </div>
      )}

      <div className="grid lg:grid-cols-3 gap-6">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 space-y-4">
          <div>
            <h3 className="text-lg font-semibold text-gray-900 dark:text-white">Roles</h3>
            <p className="text-sm text-gray-600 dark:text-gray-400">Select a role to view and edit permissions</p>
          </div>

          <div className="space-y-2">
            {roles.map(role => (
              <button
                key={role.id}
                onClick={() => fetchRoleDetails(role.id)}
                className={`w-full text-left p-3 rounded-lg border transition ${
                  selectedRole?.role.id === role.id
                    ? 'border-indigo-600 bg-indigo-50 dark:bg-indigo-900/20'
                    : 'border-gray-200 dark:border-gray-700 hover:bg-gray-50 dark:hover:bg-gray-700'
                }`}
              >
                <div className="flex items-start justify-between">
                  <div className="flex items-start gap-2">
                    <Shield className="w-5 h-5 mt-0.5 text-indigo-600 dark:text-indigo-400" />
                    <div>
                      <div className="font-medium text-gray-900 dark:text-white">{role.name}</div>
                    </div>
                  </div>
                </div>
              </button>
            ))}
          </div>
        </div>

        {/* Role Details */}
        <div className="lg:col-span-2 bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          {selectedRole ? (
            <div className="space-y-6">
              <div className="flex items-start justify-between">
                <div>
                  <h2 className="text-xl font-semibold text-gray-900 dark:text-white">{selectedRole.role.name}</h2>
                  <p className="text-sm text-gray-600 dark:text-gray-400 mt-1">{selectedRole.role.description}</p>
                  {selectedRole.role.is_system && (
                    <p className="text-xs text-amber-700 dark:text-amber-300 mt-2">System role: permissions/details are read-only.</p>
                  )}
                </div>
                <div className="flex gap-2">
                  <button
                    disabled={selectedRole.role.is_system}
                    onClick={() => setEditingPermissions(!editingPermissions)}
                    className="inline-flex items-center gap-2 px-3 py-2 bg-indigo-50 dark:bg-indigo-900/30 text-indigo-700 dark:text-indigo-200 rounded-lg hover:bg-indigo-100 dark:hover:bg-indigo-900/50 font-medium disabled:opacity-50 disabled:cursor-not-allowed"
                  >
                    <Edit className="w-4 h-4" />
                    {editingPermissions ? 'Done Editing' : 'Edit Permissions'}
                  </button>
                  <button
                    disabled={selectedRole.role.is_system}
                    onClick={() => deleteRole(selectedRole.role.id)}
                    className="inline-flex items-center gap-2 px-3 py-2 bg-red-50 dark:bg-red-900/30 text-red-700 dark:text-red-200 rounded-lg hover:bg-red-100 dark:hover:bg-red-900/50 font-medium disabled:opacity-50 disabled:cursor-not-allowed"
                  >
                    <Trash2 className="w-4 h-4" />
                    Delete Role
                  </button>
                </div>
              </div>

              {/* Edit Role Details */}
              <div className="border border-gray-200 dark:border-gray-700 rounded-lg p-4 space-y-3 bg-blue-50 dark:bg-blue-900/20">
                <h3 className="text-sm font-medium text-gray-700 dark:text-gray-300">✏️ Edit Role Details</h3>
                  <div className="grid md:grid-cols-2 gap-4">
                    <div className="space-y-2">
                      <label htmlFor="edit_role_name" className="block text-sm font-medium text-gray-700 dark:text-gray-300">Role Name</label>
                      <input
                        id="edit_role_name"
                        name="edit_role_name"
                        type="text"
                        value={editRole.name}
                        onChange={(e) => setEditRole({ ...editRole, name: e.target.value })}
                        autoComplete="off"
                        spellCheck="false"
                        onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                        className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
                      />
                    </div>
                    <div className="space-y-2">
                      <label htmlFor="edit_role_description" className="block text-sm font-medium text-gray-700 dark:text-gray-300">Description</label>
                      <textarea
                        id="edit_role_description"
                        name="edit_role_description"
                        value={editRole.description}
                        onChange={(e) => setEditRole({ ...editRole, description: e.target.value })}
                        className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
                        rows="2"
                      />
                    </div>
                    <div className="md:col-span-2">
                      <label className="flex items-center gap-2 p-3 border border-gray-200 dark:border-gray-700 rounded-lg bg-white dark:bg-gray-700 cursor-pointer hover:bg-gray-50 dark:hover:bg-gray-600">
                        <input
                          id="edit_role_multiple_branches"
                          name="edit_role_multiple_branches"
                          type="checkbox"
                          checked={editRole.can_have_multiple_branches}
                          onChange={(e) => setEditRole({ ...editRole, can_have_multiple_branches: e.target.checked })}
                          className="w-4 h-4"
                        />
                        <div>
                          <div className="text-sm font-medium text-gray-900 dark:text-white">Can Have Multiple Branch Assignment</div>
                          <div className="text-xs text-gray-600 dark:text-gray-400">Users with this role can be assigned to multiple branches</div>
                        </div>
                      </label>
                    </div>
                  </div>
                  <div className="flex gap-2">
                    <button
                      onClick={updateRole}
                      disabled={!editRole.name.trim() || selectedRole.role.is_system}
                      className="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed font-medium"
                    >
                      Save Details
                    </button>
                    <button
                      onClick={() => setEditRole({
                        name: selectedRole.role.name || '',
                        description: selectedRole.role.description || '',
                        can_have_multiple_branches: selectedRole.role.can_have_multiple_branches || false
                      })}
                      className="px-4 py-2 border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700"
                    >
                      Cancel
                    </button>
                  </div>
                </div>

              {/* Permissions Section */}
              <div>
                <div className="flex items-center justify-between mb-4">
                  <h3 className="text-sm font-medium text-gray-700 dark:text-gray-300">Permissions</h3>
                  {!editingPermissions && (
                    <button
                      onClick={() => setEditingPermissions(true)}
                      className="text-xs px-2 py-1 bg-indigo-100 dark:bg-indigo-900/30 text-indigo-700 dark:text-indigo-200 rounded hover:bg-indigo-200 dark:hover:bg-indigo-900/50"
                    >
                      Edit Permissions
                    </button>
                  )}
                </div>
                {editingPermissions ? (
                  <div className="space-y-4 border border-indigo-200 dark:border-indigo-700 rounded-lg p-4 bg-indigo-50 dark:bg-indigo-900/20">
                    <div className="flex items-center justify-between mb-3">
                      <h4 className="font-medium text-gray-900 dark:text-white">Update Permissions</h4>
                      <button
                        onClick={() => setEditingPermissions(false)}
                        className="text-xs text-gray-500 dark:text-gray-400 hover:text-gray-700 dark:hover:text-gray-200"
                      >
                        Close
                      </button>
                    </div>
                    {Object.entries(groupPermissionsByResource()).map(([resource, perms]) => (
                      <div key={resource} className="border border-gray-200 dark:border-gray-700 rounded-lg p-4">
                        <h4 className="font-medium text-gray-900 dark:text-white mb-2 capitalize">{resource}</h4>
                        <div className="space-y-2">
                          {perms.map(perm => {
                            const checkboxId = `perm-${resource}-${perm.id}`;
                            return (
                              <label key={perm.id} htmlFor={checkboxId} className="flex items-start gap-2 cursor-pointer">
                                <input
                                  id={checkboxId}
                                  name="permission_ids"
                                  type="checkbox"
                                  checked={selectedPermissions.includes(perm.id)}
                                  onChange={(e) => {
                                    if (e.target.checked) {
                                      setSelectedPermissions([...selectedPermissions, perm.id]);
                                    } else {
                                      setSelectedPermissions(selectedPermissions.filter(id => id !== perm.id));
                                    }
                                  }}
                                  className="mt-1"
                                />
                                <div>
                                  <div className="text-sm font-medium text-gray-900 dark:text-white">{perm.name}</div>
                                  <div className="text-xs text-gray-500 dark:text-gray-400">{perm.description}</div>
                                </div>
                              </label>
                            );
                          })}
                        </div>
                      </div>
                    ))}
                    <div className="flex gap-2 pt-4 border-t border-indigo-200 dark:border-indigo-700">
                      <button
                        onClick={updateRolePermissions}
                        disabled={selectedRole.role.is_system}
                        className="px-4 py-2 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 font-medium disabled:opacity-50 disabled:cursor-not-allowed"
                      >
                        Save Changes
                      </button>
                      <button
                        onClick={() => {
                          setEditingPermissions(false);
                          setSelectedPermissions(selectedRole.permissions.map(p => p.id));
                        }}
                        className="px-4 py-2 border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700"
                      >
                        Cancel
                      </button>
                    </div>
                  </div>
                ) : (
                  <div className="space-y-2">
                    {Object.entries(
                      selectedRole.permissions.reduce((acc, perm) => {
                        if (!acc[perm.resource]) acc[perm.resource] = [];
                        acc[perm.resource].push(perm);
                        return acc;
                      }, {})
                    ).map(([resource, perms]) => (
                      <div key={resource} className="border border-gray-200 dark:border-gray-700 rounded-lg p-3">
                        <h4 className="font-medium text-gray-900 dark:text-white mb-2 capitalize">{resource}</h4>
                        <div className="flex flex-wrap gap-2">
                          {perms.map(perm => (
                            <span key={perm.id} className="px-2 py-1 bg-indigo-100 dark:bg-indigo-900/30 text-indigo-800 dark:text-indigo-300 text-xs rounded">
                              {perm.action}
                            </span>
                          ))}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          ) : (
            <div className="text-center text-gray-500 dark:text-gray-400 py-12">
              Select a role to view details
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
