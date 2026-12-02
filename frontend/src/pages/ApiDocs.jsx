import React from 'react';
import { useApp } from '../context/AppContext';
import { BookOpen, Lock, Unlock } from 'lucide-react';

export function ApiDocs() {
  const { user, hasPermission } = useApp();

  const endpoints = [
    {
      method: 'GET',
      path: '/api/customers',
      description: 'List customers (supports pagination and search)',
      params: '?page=1&pageSize=20&search=keyword',
      permission: null, // Available to all authenticated users
      roles: 'All authenticated users'
    },
    {
      method: 'POST',
      path: '/api/customers',
      description: 'Create a new customer',
      permission: 'customers.create',
      roles: 'Users with customers.create permission'
    },
    {
      method: 'GET',
      path: '/api/users',
      description: 'List users (supports pagination and search)',
      params: '?page=1&pageSize=20&search=keyword',
      permission: 'users.manage',
      roles: 'Users with users.manage permission'
    },
    {
      method: 'POST',
      path: '/api/users',
      description: 'Create a new user',
      permission: 'users.manage',
      roles: 'Users with users.manage permission'
    },
    {
      method: 'GET',
      path: '/api/mandates',
      description: 'List mandates with filtering',
      params: '?customer_id=1&status=active',
      permission: 'mandates.read',
      roles: 'Users with mandates.read permission'
    },
    {
      method: 'POST',
      path: '/api/mandates',
      description: 'Request a direct debit mandate',
      permission: 'mandates.create',
      roles: 'Users with mandates.create permission'
    },
    {
      method: 'POST',
      path: '/api/mandates/:id/liquidate',
      description: 'Liquidate a mandate',
      permission: 'mandates.liquidate',
      roles: 'Users with mandates.liquidate permission'
    },
    {
      method: 'GET',
      path: '/api/payments',
      description: 'List payments with filtering',
      params: '?mandate_id=1&status=pending',
      permission: 'payments.read',
      roles: 'Users with payments.read permission'
    },
    {
      method: 'GET',
      path: '/api/reports/customer',
      description: 'Generate customer reports',
      permission: 'reports.read',
      roles: 'Users with reports.read permission'
    },
    {
      method: 'GET',
      path: '/api/reports/office',
      description: 'Generate office reports',
      permission: 'reports.read',
      roles: 'Users with reports.read permission'
    },
    {
      method: 'GET',
      path: '/api/system/status',
      description: 'View system status and health',
      permission: 'system.read',
      roles: 'Users with system.read permission'
    },
    {
      method: 'GET',
      path: '/api/roles',
      description: 'List all roles and permissions',
      permission: 'roles.manage',
      roles: 'Users with roles.manage permission'
    }
  ];

  const userHasAccess = (endpoint) => {
    if (!endpoint.permission) return true;
    return hasPermission(endpoint.permission);
  };

  return (
    <div className="w-full">
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow-sm p-6">
        <div className="flex items-center gap-3 mb-6">
          <BookOpen className="w-8 h-8 text-indigo-600" />
          <div>
            <h1 className="text-2xl font-bold text-gray-900 dark:text-gray-100">API Documentation</h1>
            <p className="text-sm text-gray-600 dark:text-gray-400 mt-1">
              Complete reference for the Masco Finance CRDB API
            </p>
          </div>
        </div>

        {/* Rate Limiting Info */}
        <div className="bg-blue-50 dark:bg-blue-900/20 border border-blue-200 dark:border-blue-800 rounded-lg p-4 mb-6">
          <h3 className="font-semibold text-blue-900 dark:text-blue-100 mb-2">Rate Limiting</h3>
          <p className="text-sm text-blue-800 dark:text-blue-200">
            All API endpoints are rate-limited to 100 requests per minute per user. 
            Rate limit headers are included in the response:
          </p>
          <ul className="mt-2 text-sm text-blue-800 dark:text-blue-200 list-disc list-inside">
            <li><code className="bg-blue-100 dark:bg-blue-900/40 px-1 rounded">X-RateLimit-Limit</code>: Maximum requests allowed</li>
            <li><code className="bg-blue-100 dark:bg-blue-900/40 px-1 rounded">X-RateLimit-Remaining</code>: Remaining requests in the window</li>
            <li><code className="bg-blue-100 dark:bg-blue-900/40 px-1 rounded">X-RateLimit-Reset</code>: Unix timestamp when the limit resets</li>
          </ul>
        </div>

        {/* Authentication Info */}
        <div className="bg-yellow-50 dark:bg-yellow-900/20 border border-yellow-200 dark:border-yellow-800 rounded-lg p-4 mb-6">
          <h3 className="font-semibold text-yellow-900 dark:text-yellow-100 mb-2">Authentication</h3>
          <p className="text-sm text-yellow-800 dark:text-yellow-200">
            All API requests require authentication using a JWT token. Include the token in the Authorization header:
          </p>
          <code className="block mt-2 bg-yellow-100 dark:bg-yellow-900/40 px-3 py-2 rounded text-sm text-yellow-900 dark:text-yellow-100">
            Authorization: Bearer YOUR_JWT_TOKEN
          </code>
        </div>

        {/* Current User Info */}
        <div className="bg-indigo-50 dark:bg-indigo-900/20 border border-indigo-200 dark:border-indigo-800 rounded-lg p-4 mb-6">
          <h3 className="font-semibold text-indigo-900 dark:text-indigo-100 mb-2">Your Access Level</h3>
          <div className="text-sm text-indigo-800 dark:text-indigo-200">
            <p className="mb-2"><strong>User:</strong> {user?.email || 'Unknown'}</p>
            <p className="mb-2">
              <strong>Roles:</strong> {user?.roles && user.roles.length > 0 
                ? user.roles.map(r => r.name || r).join(', ')
                : 'No roles assigned'}
            </p>
            <p className="mb-2"><strong>Permissions:</strong> {user?.permissions?.length || 0} granted via roles</p>
            <p className="text-xs mt-2 text-indigo-700 dark:text-indigo-300">
              <strong>Note:</strong> Permissions are inherited from your assigned roles. This API documentation requires <code className="bg-indigo-100 dark:bg-indigo-900/40 px-1 rounded">system.read</code> permission.
            </p>
          </div>
        </div>

        {/* Endpoints */}
        <h2 className="text-xl font-semibold text-gray-900 dark:text-gray-100 mb-4">API Endpoints</h2>
        <div className="space-y-4">
          {endpoints.map((endpoint, idx) => {
            const hasAccess = userHasAccess(endpoint);
            return (
              <div 
                key={idx}
                className={`border rounded-lg p-4 ${
                  hasAccess 
                    ? 'border-gray-200 dark:border-gray-700 bg-white dark:bg-gray-900' 
                    : 'border-gray-300 dark:border-gray-600 bg-gray-50 dark:bg-gray-800/50 opacity-75'
                }`}
              >
                <div className="flex items-start justify-between mb-2">
                  <div className="flex items-center gap-3">
                    <span className={`px-2 py-1 rounded text-xs font-semibold ${
                      endpoint.method === 'GET' 
                        ? 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-300' 
                        : 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-300'
                    }`}>
                      {endpoint.method}
                    </span>
                    <code className="text-sm font-mono text-gray-900 dark:text-gray-100">
                      {endpoint.path}
                    </code>
                  </div>
                  {hasAccess ? (
                    <Unlock className="w-5 h-5 text-green-600 dark:text-green-400" title="You have access" />
                  ) : (
                    <Lock className="w-5 h-5 text-red-600 dark:text-red-400" title="Access restricted" />
                  )}
                </div>
                <p className="text-sm text-gray-700 dark:text-gray-300 mb-2">
                  {endpoint.description}
                </p>
                {endpoint.params && (
                  <div className="mb-2">
                    <span className="text-xs font-semibold text-gray-600 dark:text-gray-400">Query Parameters:</span>
                    <code className="block mt-1 bg-gray-100 dark:bg-gray-900/50 px-2 py-1 rounded text-xs text-gray-800 dark:text-gray-200">
                      {endpoint.params}
                    </code>
                  </div>
                )}
                <div className="flex items-center gap-2 text-xs">
                  <span className="text-gray-600 dark:text-gray-400">Required Role/Permission:</span>
                  <span className={`px-2 py-0.5 rounded ${
                    hasAccess
                      ? 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-300'
                      : 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-300'
                  }`}>
                    {endpoint.roles}
                  </span>
                </div>
              </div>
            );
          })}
        </div>

        {/* Pagination Info */}
        <div className="mt-8 bg-gray-50 dark:bg-gray-800 border border-gray-200 dark:border-gray-700 rounded-lg p-4">
          <h3 className="font-semibold text-gray-900 dark:text-gray-100 mb-2">Pagination</h3>
          <p className="text-sm text-gray-700 dark:text-gray-300 mb-3">
            List endpoints support pagination with the following query parameters:
          </p>
          <ul className="text-sm text-gray-700 dark:text-gray-300 space-y-2">
            <li>
              <code className="bg-gray-200 dark:bg-gray-700 px-2 py-1 rounded">page</code>
              {' '}- Page number (default: 1)
            </li>
            <li>
              <code className="bg-gray-200 dark:bg-gray-700 px-2 py-1 rounded">pageSize</code>
              {' '}- Number of items per page (default: 20, max: 100)
            </li>
            <li>
              <code className="bg-gray-200 dark:bg-gray-700 px-2 py-1 rounded">search</code>
              {' '}- Search keyword for filtering results
            </li>
          </ul>
          <p className="text-sm text-gray-700 dark:text-gray-300 mt-3">
            Response includes pagination metadata: <code className="bg-gray-200 dark:bg-gray-700 px-1 rounded">total</code>, 
            {' '}<code className="bg-gray-200 dark:bg-gray-700 px-1 rounded">page</code>, 
            {' '}<code className="bg-gray-200 dark:bg-gray-700 px-1 rounded">pageSize</code>
          </p>
        </div>
      </div>
    </div>
  );
}