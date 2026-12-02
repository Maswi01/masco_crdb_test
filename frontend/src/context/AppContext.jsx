import React, { createContext, useContext } from 'react';

export const AppContext = createContext(null);

export const useApp = () => {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used within AppContext.Provider');
  return ctx;
};

export const createPermissionHelpers = (user) => ({
  hasPermission: (permission) => {
    if (!user || !user.permissions) return false;
    return user.permissions.includes(permission);
  },
  hasAnyPermission: (permissions) => {
    if (!user || !user.permissions) return false;
    return permissions.some(p => user.permissions.includes(p));
  },
  hasAllBranches: () => {
    return user?.has_all_branches === true;
  },
  hasAccessToBranch: (branchId) => {
    if (!user) return false;
    if (user.has_all_branches) return true;
    return user.branch_ids?.includes(branchId) || false;
  },
});
