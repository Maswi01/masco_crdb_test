import React, { useState, useEffect } from 'react';
import { Shield, Building2, Globe, Save, X, AlertCircle } from 'lucide-react';
import { useApp } from '../context/AppContext';
import { API_BASE_URL } from '../api';

export default function UserRolesEditor({ userId, userName, onClose, onSaved }) {
  const { authToken } = useApp();
  const [roles, setRoles] = useState([]);
  const [branches, setBranches] = useState([]);
  const [userRoles, setUserRoles] = useState([]);
  const [userBranchIds, setUserBranchIds] = useState([]);
  const [hasAllBranches, setHasAllBranches] = useState(false);
  const [selectedRoles, setSelectedRoles] = useState([]);
  const [selectedBranches, setSelectedBranches] = useState([]);
  const [allBranchesChecked, setAllBranchesChecked] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    fetchData();
  }, [userId]);

  const fetchData = async () => {
    try {
      // Fetch all roles
      const rolesRes = await fetch(`${API_BASE_URL}/api/roles`, {
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (rolesRes.ok) {
        const rolesData = await rolesRes.json();
        setRoles(rolesData || []);
      }

      // Fetch all branches
      const branchesRes = await fetch(`${API_BASE_URL}/api/branches`, {
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (branchesRes.ok) {
        const branchesData = await branchesRes.json();
        setBranches(branchesData || []);
      }

      // Fetch user's current roles and permissions
      const userRes = await fetch(`${API_BASE_URL}/api/users/${userId}/roles-permissions`, {
        headers: { Authorization: `Bearer ${authToken}` }
      });
      if (userRes.ok) {
        const userData = await userRes.json();
        setUserRoles(userData.roles || []);
        setSelectedRoles(userData.roles?.map(r => r.id) || []);
        
        const branchIds = userData.branch_ids || [];
        setUserBranchIds(branchIds);
        setSelectedBranches(branchIds);
        
        const allBranches = userData.has_all_branches || false;
        setHasAllBranches(allBranches);
        setAllBranchesChecked(allBranches);
      }
    } catch (err) {
      setError('Error loading data: ' + err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleSave = async () => {
    setSaving(true);
    setError('');
    try {
      // Update roles
      const rolesRes = await fetch(`${API_BASE_URL}/api/users/${userId}/roles`, {
        method: 'PATCH',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${authToken}`
        },
        body: JSON.stringify({ role_ids: selectedRoles })
      });
      if (!rolesRes.ok) {
        throw new Error('Failed to update roles');
      }

      // Update branch access
      const branchRes = await fetch(`${API_BASE_URL}/api/users/${userId}/branch-access`, {
        method: 'PATCH',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${authToken}`
        },
        body: JSON.stringify({
          has_all_branches: allBranchesChecked,
          branch_ids: allBranchesChecked ? [] : selectedBranches
        })
      });
      if (!branchRes.ok) {
        throw new Error('Failed to update branch access');
      }

      if (onSaved) onSaved();
      if (onClose) onClose();
    } catch (err) {
      setError(err.message);
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="fixed inset-0 bg-black/50 flex items-center justify-center z-50">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-6 max-w-2xl w-full mx-4">
          <div className="text-center text-gray-600 dark:text-gray-300">Loading...</div>
        </div>
      </div>
    );
  }

  return (
    <div className="fixed inset-0 bg-black/50 flex items-center justify-center z-50 overflow-y-auto">
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-6 max-w-2xl w-full mx-4 my-8">
        <div className="flex items-start justify-between mb-6">
          <div>
            <h2 className="text-xl font-semibold text-gray-900 dark:text-white">Manage User Access</h2>
            <p className="text-sm text-gray-600 dark:text-gray-400 mt-1">{userName}</p>
          </div>
          <button
            onClick={onClose}
            className="p-2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {error && (
          <div className="flex items-center gap-2 p-3 bg-red-50 dark:bg-red-900/20 border border-red-200 dark:border-red-800 rounded-lg mb-4">
            <AlertCircle className="w-5 h-5 text-red-600 dark:text-red-400" />
            <span className="text-sm text-red-800 dark:text-red-300">{error}</span>
          </div>
        )}

        <div className="space-y-6">
          {/* Roles Section */}
          <div>
            <div className="flex items-center gap-2 mb-3">
              <Shield className="w-5 h-5 text-indigo-600 dark:text-indigo-400" />
              <h3 className="text-lg font-medium text-gray-900 dark:text-white">Roles</h3>
            </div>
            <div className="border border-gray-200 dark:border-gray-700 rounded-lg p-4 space-y-2">
              {roles.map(role => (
                <label key={role.id} className="flex items-start gap-3 cursor-pointer p-2 hover:bg-gray-50 dark:hover:bg-gray-700 rounded">
                  <input
                    type="checkbox"
                    checked={selectedRoles.includes(role.id)}
                    onChange={(e) => {
                      if (e.target.checked) {
                        setSelectedRoles([...selectedRoles, role.id]);
                      } else {
                        setSelectedRoles(selectedRoles.filter(id => id !== role.id));
                      }
                    }}
                    className="mt-1"
                  />
                  <div className="flex-1">
                    <div className="font-medium text-gray-900 dark:text-white">{role.name}</div>
                    <div className="text-sm text-gray-600 dark:text-gray-400">{role.description}</div>
                    {role.is_system && (
                      <span className="text-xs text-amber-600 dark:text-amber-400">System Role</span>
                    )}
                  </div>
                </label>
              ))}
            </div>
          </div>

          {/* Branch Access Section */}
          <div>
            <div className="flex items-center gap-2 mb-3">
              <Building2 className="w-5 h-5 text-indigo-600 dark:text-indigo-400" />
              <h3 className="text-lg font-medium text-gray-900 dark:text-white">Branch Access</h3>
            </div>
            <div className="border border-gray-200 dark:border-gray-700 rounded-lg p-4 space-y-3">
              <label className="flex items-center gap-3 cursor-pointer p-2 bg-indigo-50 dark:bg-indigo-900/20 rounded border border-indigo-200 dark:border-indigo-800">
                <input
                  type="checkbox"
                  checked={allBranchesChecked}
                  onChange={(e) => {
                    setAllBranchesChecked(e.target.checked);
                    if (e.target.checked) {
                      setSelectedBranches([]);
                    }
                  }}
                  className="mt-0.5"
                />
                <div className="flex-1">
                  <div className="flex items-center gap-2">
                    <Globe className="w-4 h-4 text-indigo-600 dark:text-indigo-400" />
                    <span className="font-medium text-gray-900 dark:text-white">All Branches</span>
                  </div>
                  <div className="text-sm text-gray-600 dark:text-gray-400">User can access all branches</div>
                </div>
              </label>

              {!allBranchesChecked && (
                <div className="space-y-2 pl-2 border-l-2 border-gray-200 dark:border-gray-700 ml-2">
                  {branches.map(branch => (
                    <label key={branch.id} className="flex items-center gap-3 cursor-pointer p-2 hover:bg-gray-50 dark:hover:bg-gray-700 rounded">
                      <input
                        type="checkbox"
                        checked={selectedBranches.includes(branch.id)}
                        onChange={(e) => {
                          if (e.target.checked) {
                            setSelectedBranches([...selectedBranches, branch.id]);
                          } else {
                            setSelectedBranches(selectedBranches.filter(id => id !== branch.id));
                          }
                        }}
                      />
                      <span className="text-gray-900 dark:text-white">{branch.branch_name}</span>
                    </label>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* Action Buttons */}
          <div className="flex gap-3 pt-4 border-t border-gray-200 dark:border-gray-700">
            <button
              onClick={handleSave}
              disabled={saving || selectedRoles.length === 0}
              className="flex-1 flex items-center justify-center gap-2 px-4 py-2 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <Save className="w-4 h-4" />
              {saving ? 'Saving...' : 'Save Changes'}
            </button>
            <button
              onClick={onClose}
              disabled={saving}
              className="flex-1 px-4 py-2 border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700 disabled:opacity-50"
            >
              Cancel
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
