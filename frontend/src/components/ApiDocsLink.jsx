import React from 'react';
import { useApp } from '../context/AppContext';
import { Link } from 'react-router-dom';

export function ApiDocsLink() {
  const { hasPermission } = useApp();

  return (
    <div className="p-4">
      {hasPermission('view_api_docs') && (
        <Link to="/api-docs" className="text-blue-600 hover:underline">
          API Documentation
        </Link>
      )}
      {!hasPermission('view_api_docs') && (
        <p className="text-gray-500">You do not have permission to view API documentation.</p>
      )}
    </div>
  );
}