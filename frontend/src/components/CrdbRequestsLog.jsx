import React, { useState, useEffect, useMemo } from 'react';
import { API_BASE_URL, isUserBusy } from '../api';
import { useApp } from '../context/AppContext';

export default function CrdbRequestsLog() {
  const { authToken } = useApp();
  const [allRequests, setAllRequests] = useState([]);
  const [loading, setLoading] = useState(false);
  const [selectedRequest, setSelectedRequest] = useState(null);
  const [showModal, setShowModal] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(false);

  // Pagination
  const [page, setPage] = useState(1);
  const pageSize = 20;

  // Filters
  const [statusFilter, setStatusFilter] = useState('');

  useEffect(() => {
    fetchRequests();
    if (autoRefresh) {
      const interval = setInterval(() => { if (!isUserBusy()) fetchRequests(); }, 5000); // Refresh every 5 seconds (paused while typing)
      return () => clearInterval(interval);
    }
  }, [statusFilter, autoRefresh]);

  const fetchRequests = async () => {
    setLoading(true);
    try {
      const response = await fetch(`${API_BASE_URL}/api/system/crdb-calls`, {
        headers: {
          'Authorization': `Bearer ${authToken}`,
          'Content-Type': 'application/json',
        },
      });
      if (!response.ok) throw new Error('Failed to fetch CRDB requests');
      const data = await response.json();
      
      // Store all requests, then filter client-side
      let filtered = [...(data.outbound || [])].sort((a, b) => {
        const aTime = new Date(a.time || 0).getTime();
        const bTime = new Date(b.time || 0).getTime();
        return bTime - aTime;
      });
      
      if (statusFilter) {
        const statusCode = parseInt(statusFilter);
        filtered = filtered.filter(req => req.http_status === statusCode);
      }
      
      setAllRequests(filtered);
      setPage(1); // Reset to page 1 when filter changes
    } catch (error) {
      console.error('Failed to fetch CRDB requests:', error);
    } finally {
      setLoading(false);
    }
  };

  // Paginate requests
  const paginatedRequests = useMemo(() => {
    const start = (page - 1) * pageSize;
    const end = start + pageSize;
    return allRequests.slice(start, end);
  }, [allRequests, page, pageSize]);

  const totalPages = Math.ceil(allRequests.length / pageSize);

  const getStatusColor = (status) => {
    if (status === 200) return 'bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200';
    if (status >= 400 && status < 500) return 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200';
    if (status >= 500) return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200';
    return 'bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-200';
  };

  const getCrdbStatusColor = (crdbCode) => {
    if (crdbCode === 1000) return 'bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200';
    if (crdbCode === 1001) return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200';
    return 'bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-200';
  };

  const copyCurl = (curl) => {
    navigator.clipboard.writeText(curl);
    alert('Curl command copied to clipboard!');
  };

  return (
    <div className="space-y-6 w-full">
      {/* Header */}
      <div>
        <h1 className="text-4xl font-bold text-gray-800 dark:text-gray-100 mb-2">CRDB Outbound Requests</h1>
        <p className="text-gray-600 dark:text-gray-400">View all requests sent to CRDB with curl commands and responses</p>
      </div>

      {/* Controls */}
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
        <div className="flex flex-wrap items-end gap-4">
          {/* Status Filter */}
          <div className="flex-1 min-w-[200px]">
            <label htmlFor="crdb_http_status" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
              HTTP Status
            </label>
            <select
              id="crdb_http_status"
              name="crdb_http_status"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-900 text-gray-900 dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-blue-500"
            >
              <option value="">All Status Codes</option>
              <option value="200">200 Success</option>
              <option value="400">400 Bad Request</option>
              <option value="409">409 Conflict</option>
              <option value="500">500+ Server Error</option>
            </select>
          </div>

          {/* Auto-refresh Toggle */}
          <div className="flex items-center gap-2">
            <label htmlFor="crdb_auto_refresh" className="flex items-center gap-2 cursor-pointer">
              <input
                id="crdb_auto_refresh"
                name="crdb_auto_refresh"
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => setAutoRefresh(e.target.checked)}
                className="w-4 h-4 rounded"
              />
              <span className="text-sm font-medium text-gray-700 dark:text-gray-300">Auto-refresh (5s)</span>
            </label>
          </div>

          {/* Refresh Button */}
          <button
            onClick={fetchRequests}
            className="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700 transition font-medium"
          >
            Refresh
          </button>
        </div>
      </div>

      {/* Total Count */}
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-4">
        <p className="text-gray-700 dark:text-gray-300">
          Showing <strong>{paginatedRequests.length}</strong> of <strong>{allRequests.length}</strong> outbound requests
        </p>
      </div>

      {/* Requests Table */}
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow overflow-hidden">
        {loading ? (
          <div className="p-8 text-center text-gray-500 dark:text-gray-400">Loading...</div>
        ) : allRequests.length === 0 ? (
          <div className="p-8 text-center text-gray-500 dark:text-gray-400">No outbound requests found</div>
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="bg-gray-50 dark:bg-gray-700 border-b border-gray-200 dark:border-gray-600">
                  <tr>
                    <th className="px-6 py-3 text-left font-semibold text-gray-900 dark:text-gray-100">Time</th>
                    <th className="px-6 py-3 text-left font-semibold text-gray-900 dark:text-gray-100">HTTP Status</th>
                    <th className="px-6 py-3 text-left font-semibold text-gray-900 dark:text-gray-100">CRDB Status</th>
                    <th className="px-6 py-3 text-left font-semibold text-gray-900 dark:text-gray-100">Checksum</th>
                    <th className="px-6 py-3 text-left font-semibold text-gray-900 dark:text-gray-100">Message</th>
                    <th className="px-6 py-3 text-center font-semibold text-gray-900 dark:text-gray-100">Action</th>
                  </tr>
                </thead>
                <tbody>
                  {paginatedRequests.map((req, idx) => (
                    <tr key={idx} className="border-b border-gray-200 dark:border-gray-700 hover:bg-gray-50 dark:hover:bg-gray-900">
                      <td className="px-6 py-3 text-xs text-gray-600 dark:text-gray-400">
                        {new Date(req.time).toLocaleString()}
                      </td>
                      <td className="px-6 py-3">
                        <span className={`px-3 py-1 rounded-full text-xs font-semibold ${getStatusColor(req.http_status)}`}>
                          {req.http_status}
                        </span>
                      </td>
                      <td className="px-6 py-3">
                        {req.crdb_code ? (
                          <span className={`px-3 py-1 rounded-full text-xs font-semibold ${getCrdbStatusColor(req.crdb_code)}`}>
                            {req.crdb_code === 1000 ? 'Success' : 'Failed'}
                          </span>
                        ) : (
                          <span className="text-gray-500 dark:text-gray-400">-</span>
                        )}
                      </td>
                      <td className="px-6 py-3 font-mono text-xs text-gray-600 dark:text-gray-400 max-w-xs truncate">
                        {req.checksum}
                      </td>
                      <td className="px-6 py-3 text-xs text-gray-600 dark:text-gray-400 max-w-xs truncate">
                        {req.crdb_message || '-'}
                      </td>
                      <td className="px-6 py-3 text-center">
                        <button
                          onClick={() => {
                            setSelectedRequest(req);
                            setShowModal(true);
                          }}
                          className="text-blue-600 dark:text-blue-400 hover:text-blue-800 dark:hover:text-blue-300 font-semibold"
                        >
                          View
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Pagination Controls */}
            <div className="bg-gray-50 dark:bg-gray-900 px-6 py-4 flex items-center justify-between border-t border-gray-200 dark:border-gray-700">
              <div className="text-sm text-gray-600 dark:text-gray-400">
                Page <strong>{page}</strong> of <strong>{totalPages}</strong>
              </div>
              <div className="flex gap-2">
                <button
                  onClick={() => setPage(Math.max(1, page - 1))}
                  disabled={page <= 1}
                  className="px-4 py-2 text-sm font-medium border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-800 text-gray-700 dark:text-gray-300 disabled:opacity-50 disabled:cursor-not-allowed hover:bg-gray-100 dark:hover:bg-gray-700"
                >
                  Previous
                </button>
                <button
                  onClick={() => setPage(Math.min(totalPages, page + 1))}
                  disabled={page >= totalPages}
                  className="px-4 py-2 text-sm font-medium border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-800 text-gray-700 dark:text-gray-300 disabled:opacity-50 disabled:cursor-not-allowed hover:bg-gray-100 dark:hover:bg-gray-700"
                >
                  Next
                </button>
              </div>
            </div>
          </>
        )}
      </div>

      {/* Modal */}
      {showModal && selectedRequest && (
        <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50 p-4">
          <div className="bg-white dark:bg-gray-800 rounded-lg shadow-lg max-w-4xl w-full max-h-[90vh] overflow-y-auto">
            <div className="p-6 border-b border-gray-200 dark:border-gray-700 sticky top-0 bg-white dark:bg-gray-800">
              <h2 className="text-xl font-bold text-gray-900 dark:text-gray-100">Request Details</h2>
            </div>
            <div className="p-6 space-y-6">
              {/* Request Info */}
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">Time</label>
                  <p className="text-gray-900 dark:text-gray-100">{new Date(selectedRequest.time).toLocaleString()}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">HTTP Status</label>
                  <p className="text-gray-900 dark:text-gray-100">{selectedRequest.http_status}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">URL</label>
                  <p className="font-mono text-xs text-gray-700 dark:text-gray-400 break-all">{selectedRequest.url}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">Checksum</label>
                  <p className="font-mono text-xs text-gray-700 dark:text-gray-400">{selectedRequest.checksum}</p>
                </div>
              </div>

              {/* Curl Command */}
              <div>
                <div className="flex items-center justify-between mb-2">
                  <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">Curl Command</label>
                  <button
                    onClick={() => copyCurl(selectedRequest.curl)}
                    className="px-3 py-1 bg-green-600 text-white text-xs rounded hover:bg-green-700 transition font-medium"
                  >
                    Copy
                  </button>
                </div>
                <pre className="bg-gray-900 text-green-400 p-4 rounded text-xs overflow-x-auto border border-gray-300 dark:border-gray-600 font-mono">
                  {selectedRequest.curl}
                </pre>
              </div>

              {/* Request Body */}
              <div>
                <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-2">Request Body</label>
                <pre className="bg-gray-100 dark:bg-gray-900 p-4 rounded text-xs overflow-x-auto border border-gray-300 dark:border-gray-600 text-gray-900 dark:text-gray-100">
                  {JSON.stringify(JSON.parse(selectedRequest.request_body), null, 2)}
                </pre>
              </div>

              {/* Response */}
              {selectedRequest.raw_response && (
                <div>
                  <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-2">Response</label>
                  <div className={`p-4 rounded text-xs overflow-x-auto border font-mono ${
                    selectedRequest.http_status === 200 
                      ? 'bg-green-50 dark:bg-green-900/20 border-green-300 dark:border-green-700 text-gray-900 dark:text-gray-100' 
                      : 'bg-red-50 dark:bg-red-900/20 border-red-300 dark:border-red-700 text-gray-900 dark:text-gray-100'
                  }`}>
                    <pre>
                      {JSON.stringify(JSON.parse(selectedRequest.raw_response), null, 2)}
                    </pre>
                  </div>
                </div>
              )}

              {/* CRDB Status Info */}
              {(selectedRequest.crdb_code || selectedRequest.crdb_message) && (
                <div className="border-t border-gray-200 dark:border-gray-700 pt-4">
                  <h3 className="font-semibold text-gray-900 dark:text-gray-100 mb-2">CRDB Response</h3>
                  <div className="grid grid-cols-2 gap-4">
                    {selectedRequest.crdb_code && (
                      <div>
                        <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">Code</label>
                        <p className="text-gray-900 dark:text-gray-100">{selectedRequest.crdb_code}</p>
                      </div>
                    )}
                    {selectedRequest.crdb_message && (
                      <div>
                        <label className="block text-sm font-semibold text-gray-700 dark:text-gray-300">Message</label>
                        <p className="text-gray-900 dark:text-gray-100">{selectedRequest.crdb_message}</p>
                      </div>
                    )}
                  </div>
                </div>
              )}
            </div>
            <div className="p-6 border-t border-gray-200 dark:border-gray-700 flex justify-end bg-gray-50 dark:bg-gray-900">
              <button
                onClick={() => setShowModal(false)}
                className="px-6 py-2 bg-gray-300 dark:bg-gray-700 text-gray-900 dark:text-gray-100 rounded-lg hover:bg-gray-400 dark:hover:bg-gray-600 transition font-medium"
              >
                Close
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
