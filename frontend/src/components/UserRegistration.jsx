import React, { useEffect, useState } from 'react';
import { Mail, Building2, ArrowLeft, Shield, Loader2 } from 'lucide-react';
import Swal from 'sweetalert2';
import { createUser, updateUser, fetchBranches } from '../api';
import { API_BASE_URL } from '../api';
import { useApp } from '../context/AppContext';

export function UserRegistration() {
  const { authToken, setCurrentPage, pageParams } = useApp();
  const editUser = pageParams?.editUser;
  const isEditMode = !!editUser;
  
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [email, setEmail] = useState('');
  const [branches, setBranches] = useState([]);
  const [roles, setRoles] = useState([]);
  const [selectedRole, setSelectedRole] = useState(null);
  const [selectedRoleObj, setSelectedRoleObj] = useState(null);
  
  // For single branch selection (Staff/Branch Manager)
  const [branchId, setBranchId] = useState('');
  
  // For multi-branch selection (Zonal)
  const [selectedBranches, setSelectedBranches] = useState([]);
  const [zonalSelectAll, setZonalSelectAll] = useState(false);
  
  const [loading, setLoading] = useState(false);
  const [loadingOptions, setLoadingOptions] = useState(false);
  const [rolesLoadError, setRolesLoadError] = useState('');

  useEffect(() => {
    const loadOptions = async () => {
      try {
        setLoadingOptions(true);
        setRolesLoadError('');
        const data = await fetchBranches(authToken);
        setBranches(data || []);

        const roleRes = await fetch(`${API_BASE_URL}/api/roles`, {
          headers: { Authorization: `Bearer ${authToken}` },
        });
        if (roleRes.ok) {
          const roleData = await roleRes.json();
          setRoles(roleData || []);
        } else {
          const roleText = await roleRes.text();
          setRoles([]);
          setRolesLoadError(roleText || 'Failed to load roles.');
        }
        
        // If editing, fetch user details
        if (isEditMode && editUser?.id) {
          const userRes = await fetch(`${API_BASE_URL}/api/users/${editUser.id}/roles-permissions`, {
            headers: { Authorization: `Bearer ${authToken}` },
          });
          if (userRes.ok) {
            const userData = await userRes.json();
            
            // Pre-fill user data
            setFirstName(editUser.first_name || editUser.firstName || '');
            setLastName(editUser.last_name || editUser.lastName || '');
            setEmail(editUser.email || '');
            
            // Set role
            if (userData.roles && userData.roles.length > 0) {
              setSelectedRole(userData.roles[0].id);
            }
            
            // Set branches based on has_all_branches or branch_ids
            if (userData.has_all_branches) {
              setSelectedBranches(data.map(b => b.id));
              setZonalSelectAll(true);
            } else if (Array.isArray(userData.branch_ids) && userData.branch_ids.length > 0) {
              setSelectedBranches(userData.branch_ids);
            } else {
              // Fallback to user's own branch
              const userBranchId = editUser.branch_id || editUser.branchId;
              if (userBranchId) {
                setBranchId(String(userBranchId));
              }
            }
          }
        }
      } catch (err) {
        setRolesLoadError(err?.message || 'Failed to load role options.');
        console.error('Failed to load options for user registration', err);
      }
      setLoadingOptions(false);
    };
    loadOptions();
  }, [authToken, isEditMode, editUser]);

  // When role changes, determine branch UI mode
  useEffect(() => {
    if (selectedRole && roles.length > 0) {
      const role = roles.find(r => r.id === selectedRole);
      setSelectedRoleObj(role);
      // Reset branch selections
      setBranchId('');
      setSelectedBranches([]);
      setZonalSelectAll(false);
    } else {
      setSelectedRoleObj(null);
    }
  }, [selectedRole, roles]);

  const getRoleBranchMode = () => {
    if (!selectedRoleObj) return null;
    const name = (selectedRoleObj.name || '').toLowerCase().trim();
    // System Admin or Director -> all branches
    if ((name.includes('system') && name.includes('admin')) || name.includes('director')) {
      return 'all';
    }
    // If role is configured to allow multiple branches -> multi
    if (selectedRoleObj.can_have_multiple_branches) {
      return 'multi';
    }
    // Branch Manager / Staff -> single branch
    return 'single';
  };

  // Get branches available for current role (exclude HQ for non-HQ roles)
  const getAvailableBranches = () => {
    const mode = getRoleBranchMode();
    if (mode === 'all') {
      // System Admin/Director can see all branches
      return branches;
    } else if (mode === 'single' || mode === 'multi') {
      // Zonal/Staff/Branch Manager: exclude HQ branch
      return branches.filter(b => (b.branch_code || '').toUpperCase() !== 'HQ');
    }
    return branches;
  };

  const handleBranchToggle = (id) => {
    if (selectedBranches.includes(id)) {
      setSelectedBranches(selectedBranches.filter(b => b !== id));
    } else {
      setSelectedBranches([...selectedBranches, id]);
    }
  };

  const handleSelectAllBranches = () => {
    if (zonalSelectAll) {
      setSelectedBranches([]);
      setZonalSelectAll(false);
    } else {
      setSelectedBranches(branches.map(b => b.id));
      setZonalSelectAll(true);
    }
  };

  const handleSubmit = async (e) => {
    e.preventDefault();

    if (!firstName || !lastName || !email) {
      Swal.fire({
        icon: 'warning',
        title: 'Missing information',
        text: 'Please fill in all required fields.',
      });
      return;
    }

    if (!email.includes('@')) {
      Swal.fire({
        icon: 'error',
        title: 'Invalid email',
        text: 'Please enter a valid email address.',
      });
      return;
    }

    if (!selectedRole) {
      Swal.fire({
        icon: 'warning',
        title: 'Select a role',
        text: 'Choose a single role for this user.',
      });
      return;
    }

    const mode = getRoleBranchMode();
    
    // Determine branch_id for user creation
    let userBranchId = null;
    
    if (mode === 'all') {
      // Auto-assign to HQ
      const hqBranch = branches.find(b => (b.branch_code || '').toUpperCase() === 'HQ');
      if (!hqBranch) {
        Swal.fire({
          icon: 'error',
          title: 'HQ branch not found',
          text: 'System Admin/Director requires HQ branch to exist.',
        });
        return;
      }
      userBranchId = hqBranch.id;
    } else if (mode === 'multi') {
      // Multi-branch role: need at least one branch selected OR select all
      if (selectedBranches.length === 0) {
        Swal.fire({
          icon: 'warning',
          title: 'Select branches',
          text: `${selectedRoleObj.name} role requires at least one branch selected.`,
        });
        return;
      }
      // Assign first selected as user's home branch
      userBranchId = selectedBranches[0];
    } else {
      // Single
      if (!branchId) {
        Swal.fire({
          icon: 'warning',
          title: 'Select a branch',
          text: 'Please select a branch for this user.',
        });
        return;
      }
      userBranchId = Number(branchId);
    }

    const payload = {
      first_name: firstName,
      last_name: lastName,
      email,
      branch_id: userBranchId,
    };

    setLoading(true);
    try {
      let userId;
      
      if (isEditMode) {
        // Update existing user
        userId = editUser.id;
        
        // Update basic info
        await updateUser(userId, {
          first_name: firstName,
          last_name: lastName,
          email,
          branch_id: userBranchId,
        }, authToken);
      } else {
        // Create new user
        const res = await createUser(payload, authToken);
        userId = res?.id;
      }

      // Assign role
      if (userId && selectedRole) {
        await fetch(`${API_BASE_URL}/api/users/${userId}/roles`, {
          method: 'PATCH',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${authToken}`,
          },
          body: JSON.stringify({ role_ids: [selectedRole] }),
        });
      }

      // For Zonal with multiple branches, assign them via branch-access endpoint
      if (userId && mode === 'multi') {
        // If all branches selected, pass has_all_branches=true
        const allSelected = selectedBranches.length === branches.length && branches.length > 0;
        await fetch(`${API_BASE_URL}/api/users/${userId}/branch-access`, {
          method: 'PATCH',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${authToken}`,
          },
          body: JSON.stringify({
            branch_ids: allSelected ? [] : selectedBranches,
            has_all_branches: allSelected,
          }),
        });
      }

      Swal.fire({
        icon: 'success',
        title: isEditMode ? 'User updated' : 'User registered',
        text: isEditMode ? 'User has been updated successfully.' : 'User has been registered successfully.',
        timer: 1500,
        showConfirmButton: false,
      });
      setFirstName('');
      setLastName('');
      setEmail('');
      setBranchId('');
      setSelectedRole(null);
      setSelectedRoleObj(null);
      setSelectedBranches([]);
      setZonalSelectAll(false);
      setTimeout(() => setCurrentPage('users'), 1600);
    } catch (err) {
      Swal.fire({
        icon: 'error',
        title: isEditMode ? 'Failed to update user' : 'Failed to create user',
        text: err.message,
      });
    } finally {
      setLoading(false);
    }
  };

  const branchMode = getRoleBranchMode();

  return (
    <div className="space-y-6 w-full">
      <div className="flex items-center gap-3">
        <button
          onClick={() => setCurrentPage('users')}
          className="inline-flex items-center gap-2 px-3 py-2 text-indigo-600 dark:text-indigo-400 hover:bg-indigo-50 dark:hover:bg-indigo-900/20 rounded-lg text-sm font-medium"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Users
        </button>
      </div>

      <div>
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">
          {isEditMode ? 'Edit User' : 'Register New User'}
        </h1>
        <p className="text-gray-600 dark:text-gray-400 text-sm mt-2">
          {isEditMode 
            ? 'Update user information. Role selection determines branch assignment.' 
            : 'Create a new user account. Role selection determines branch assignment.'}
        </p>
      </div>

      <form onSubmit={handleSubmit} autoComplete="off" className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 space-y-4">
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label htmlFor="first_name" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              First Name
            </label>
            <input
              id="first_name"
              name="first_name"
              type="search"
              autoComplete="off"
              spellCheck="false"
              data-lpignore="true"
              data-form-type="other"
              value={firstName}
              onChange={(e) => setFirstName(e.target.value)}
              className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
              required
            />
          </div>
          <div>
            <label htmlFor="last_name" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Last Name
            </label>
            <input
              id="last_name"
              name="last_name"
              type="search"
              autoComplete="off"
              spellCheck="false"
              data-lpignore="true"
              data-form-type="other"
              value={lastName}
              onChange={(e) => setLastName(e.target.value)}
              className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
              required
            />
          </div>
        </div>

        <div>
          <label htmlFor="user_email" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
            Username
          </label>
          <div className="relative">
            <Mail className="w-4 h-4 text-gray-400 absolute left-3 top-3" />
            <input
              id="user_email"
              name="email"
              type="search"
              autoComplete="off"
              spellCheck="false"
              data-lpignore="true"
              data-form-type="other"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full pl-9 pr-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
              required
            />
          </div>
        </div>

        <fieldset>
          <div className="flex items-center justify-between mb-2">
            <legend className="block text-sm font-medium text-gray-700 dark:text-gray-200">Role (select one)</legend>
            {loadingOptions && (
              <div className="inline-flex items-center gap-2 text-xs text-gray-500">
                <Loader2 className="w-4 h-4 animate-spin" /> Loading...
              </div>
            )}
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
            {roles.map((role) => {
              const roleId = `role_${role.id}`;
              return (
                <label
                  key={role.id}
                  htmlFor={roleId}
                  className="inline-flex items-start gap-2 text-sm text-gray-700 dark:text-gray-200 cursor-pointer border border-gray-200 dark:border-gray-700 rounded-lg p-2 hover:bg-gray-50 dark:hover:bg-gray-700"
                >
                  <input
                    id={roleId}
                    type="radio"
                    name="selected_role"
                    value={role.id}
                    checked={selectedRole === role.id}
                    onChange={() => setSelectedRole(role.id)}
                    className="mt-1 rounded border-gray-300 text-indigo-600 focus:ring-indigo-500"
                  />
                  <div className="flex flex-col">
                    <span className="font-medium flex items-center gap-1">
                      <Shield className="w-3 h-3 text-indigo-500" /> {role.name}
                    </span>
                    <span className="text-xs text-gray-500 dark:text-gray-400">{role.description}</span>
                  </div>
                </label>
              );
            })}
            {!loadingOptions && roles.length === 0 && (
              <div className="text-sm text-gray-600 dark:text-gray-300">
                {rolesLoadError || 'No roles available.'}
              </div>
            )}
          </div>
        </fieldset>

        {selectedRoleObj && branchMode === 'all' && (
          <div className="p-4 bg-blue-50 dark:bg-blue-900/20 border border-blue-200 dark:border-blue-800 rounded-lg">
            <p className="text-sm text-blue-800 dark:text-blue-300">
              <strong>{selectedRoleObj.name}</strong> role has access to all branches. User will be assigned to Headquarter (HQ) branch automatically.
            </p>
          </div>
        )}

        {selectedRoleObj && branchMode === 'single' && (
          <div>
            <label htmlFor="user_branch_id" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Branch (single selection)
            </label>
            <div className="relative">
              <Building2 className="w-4 h-4 text-gray-400 absolute left-3 top-3" />
              <select
                id="user_branch_id"
                name="branch_id"
                value={branchId}
                onChange={(e) => setBranchId(e.target.value)}
                className="w-full pl-9 pr-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white"
                required
              >
                <option value="">Select branch</option>
                {getAvailableBranches().map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.branch_name}
                  </option>
                ))}
              </select>
            </div>
            <p className="mt-1 text-xs text-gray-500 dark:text-gray-400">
              HQ branch is reserved for System Admin and Director roles only.
            </p>
          </div>
        )}

        {selectedRoleObj && branchMode === 'multi' && (
          <div>
            <fieldset className="space-y-2">
              <legend className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-2">
                Branches (select multiple for Zonal)
              </legend>
              <button
                type="button"
                onClick={handleSelectAllBranches}
                className="text-xs text-indigo-600 dark:text-indigo-400 hover:underline mb-2"
              >
                {zonalSelectAll ? 'Deselect All' : 'Select All'}
              </button>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-2 max-h-64 overflow-y-auto border border-gray-200 dark:border-gray-700 rounded-lg p-2">
              {getAvailableBranches().map((b) => {
                const cbId = `branch_multi_${b.id}`;
                return (
                  <label
                    key={b.id}
                    htmlFor={cbId}
                    className="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-200 cursor-pointer p-2 hover:bg-gray-50 dark:hover:bg-gray-700 rounded"
                  >
                    <input
                      id={cbId}
                      name="branch_ids"
                      type="checkbox"
                      checked={selectedBranches.includes(b.id)}
                      onChange={() => handleBranchToggle(b.id)}
                      className="rounded border-gray-300 text-indigo-600 focus:ring-indigo-500"
                    />
                    <Building2 className="w-3 h-3 text-gray-400" />
                    <span>{b.branch_name}</span>
                  </label>
                );
              })}
              </div>
              <p className="text-xs text-gray-500 dark:text-gray-400 mt-1">
                Selected: {selectedBranches.length} of {getAvailableBranches().length} branch(es)
              </p>
              <p className="text-xs text-amber-600 dark:text-amber-400 mt-1 font-medium">
                Note: HQ branch is reserved for System Admin and Director roles only.
              </p>
            </fieldset>
          </div>
        )}

        <div className="flex justify-end gap-3 pt-4">
          <button
            type="button"
            onClick={() => setCurrentPage('users')}
            className="px-4 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 text-sm font-semibold hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={loading}
            className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold disabled:opacity-60 disabled:cursor-not-allowed hover:bg-indigo-700"
          >
            {loading ? (isEditMode ? 'Updating user...' : 'Creating user...') : (isEditMode ? 'Update user' : 'Create user')}
          </button>
        </div>
      </form>
    </div>
  );
}
