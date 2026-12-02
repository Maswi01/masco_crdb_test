import React, { useState, useEffect } from 'react';
import { API_BASE_URL, isUserBusy } from '../api';
import { useApp } from '../context/AppContext';

export default function CallbackAuditLog() {
  const { authToken } = useApp();
  const [logs, setLogs] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [selectedLog, setSelectedLog] = useState(null);
  const [showModal, setShowModal] = useState(false);

  // Filters
  const [type, setType] = useState('');
  const [status, setStatus] = useState('');
  const [startDate, setStartDate] = useState('');
  const [endDate, setEndDate] = useState('');
  const [limit, setLimit] = useState(50);
  const [offset, setOffset] = useState(0);

  useEffect(() => {
    fetchLogs();
    // Background auto-refresh every 5 seconds (no spinner; paused while typing)
    const interval = setInterval(() => { if (!isUserBusy()) fetchLogs(true); }, 5000);
    return () => clearInterval(interval);
  }, [type, status, startDate, endDate, limit, offset]);

  const fetchLogs = async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const params = new URLSearchParams();
      if (type) params.append('type', type);
      if (status) params.append('status', status);
      if (startDate) params.append('startDate', startDate);
      if (endDate) params.append('endDate', endDate);
      params.append('limit', limit);
      params.append('offset', offset);

      const response = await fetch(`${API_BASE_URL}/api/crdb/callback-logs?${params.toString()}`, {
        headers: {
          'Authorization': `Bearer ${authToken}`,
          'Content-Type': 'application/json',
        },
      });
      if (!response.ok) throw new Error('Failed to fetch callback logs');
      const data = await response.json();
      setLogs(data.logs || []);
      setTotal(data.total || 0);
    } catch (error) {
      console.error('Failed to fetch callback logs:', error);
    } finally {
      setLoading(false);
    }
  };

  const handleReset = () => {
    setType('');
    setStatus('');
    setStartDate('');
    setEndDate('');
    setOffset(0);
  };

  const handleExportCSV = () => {
    if (logs.length === 0) {
      alert('No logs to export');
      return;
    }

    const headers = ['ID', 'Type', 'Request ID', 'Reference', 'Status', 'Amount', 'Transaction Ref', 'Failure Reason', 'Received At'];
    const rows = logs.map(log => [
      log.id,
      log.callback_type,
      log.request_id,
      log.reference,
      log.status,
      log.amount || '',
      log.transaction_reference || '',
      log.failure_reason || '',
      log.received_at,
    ]);

    const csv = [headers, ...rows].map(row => row.map(cell => `"${cell}"`).join(',')).join('\n');
    const blob = new Blob([csv], { type: 'text/csv' });
    const url = window.URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `callback-logs-${new Date().toISOString().split('T')[0]}.csv`;
    link.click();
  };

  const currentPage = Math.floor(offset / limit) + 1;
  const totalPages = Math.ceil(total / limit);

  return (
    <div className="min-h-screen bg-gray-100 p-6">
      <div className="w-full">
        {/* Header */}
        <div className="mb-8">
          <h1 className="text-4xl font-bold text-gray-900 mb-2">Callback Audit Log</h1>
          <p className="text-gray-600">Track all mandate approvals and payment callbacks</p>
        </div>

        {/* Filters */}
        <div className="bg-white rounded-lg shadow p-6 mb-6">
          <div className="grid grid-cols-1 md:grid-cols-5 gap-4">
            {/* Type Filter */}
            <div>
              <label htmlFor="callback_type" className="block text-sm font-medium text-gray-700 mb-1">Type</label>
              <select
                id="callback_type"
                name="callback_type"
                value={type}
                onChange={(e) => {
                  setType(e.target.value);
                  setOffset(0);
                }}
                className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500"
              >
                <option value="">All Types</option>
                <option value="mandate">Mandate Approval</option>
                <option value="payment">Payment</option>
              </select>
            </div>

            {/* Status Filter */}
            <div>
              <label htmlFor="callback_status" className="block text-sm font-medium text-gray-700 mb-1">Status</label>
              <select
                id="callback_status"
                name="callback_status"
                value={status}
                onChange={(e) => {
                  setStatus(e.target.value);
                  setOffset(0);
                }}
                className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500"
              >
                <option value="">All Status</option>
                <option value="APPROVED">Approved (Mandate)</option>
                <option value="REJECTED">Rejected (Mandate)</option>
                <option value="CANCELLED">Cancelled (Mandate)</option>
                <option value="success">Successful (Payment)</option>
                <option value="failed">Failed (Payment)</option>
                <option value="insufficient_amount">Insufficient Amount (Payment)</option>
              </select>
            </div>

            {/* Start Date */}
            <div>
              <label htmlFor="callback_start" className="block text-sm font-medium text-gray-700 mb-1">From</label>
              <input
                id="callback_start"
                name="callback_start"
                type="date"
                value={startDate}
                onChange={(e) => {
                  setStartDate(e.target.value);
                  setOffset(0);
                }}
                className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500"
              />
            </div>

            {/* End Date */}
            <div>
              <label htmlFor="callback_end" className="block text-sm font-medium text-gray-700 mb-1">To</label>
              <input
                id="callback_end"
                name="callback_end"
                type="date"
                value={endDate}
                onChange={(e) => {
                  setEndDate(e.target.value);
                  setOffset(0);
                }}
                className="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500"
              />
            </div>

            {/* Action Buttons */}
            <div className="flex items-end gap-2">
              <button
                onClick={handleReset}
                className="flex-1 px-4 py-2 text-gray-700 border border-gray-300 rounded-lg hover:bg-gray-50 transition"
              >
                Reset
              </button>
              <button
                onClick={handleExportCSV}
                className="flex-1 px-4 py-2 bg-green-600 text-white rounded-lg hover:bg-green-700 transition"
              >
                Export CSV
              </button>
            </div>
          </div>
        </div>

        {/* Results Summary */}
        <div className="bg-white rounded-lg shadow p-4 mb-6">
          <p className="text-gray-700">
            Showing <strong>{offset + 1}</strong> to <strong>{Math.min(offset + limit, total)}</strong> of <strong>{total}</strong> callback logs
          </p>
        </div>

        {/* Table */}
        <div className="bg-white rounded-lg shadow overflow-hidden">
          {loading ? (
            <div className="p-8 text-center text-gray-500">Loading...</div>
          ) : logs.length === 0 ? (
            <div className="p-8 text-center text-gray-500">No callback logs found</div>
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead className="bg-gray-50 border-b border-gray-200">
                    <tr>
                      <th className="px-6 py-3 text-left font-semibold text-gray-900">Type</th>
                      <th className="px-6 py-3 text-left font-semibold text-gray-900">Request ID</th>
                      <th className="px-6 py-3 text-left font-semibold text-gray-900">Reference</th>
                      <th className="px-6 py-3 text-left font-semibold text-gray-900">Status</th>
                      <th className="px-6 py-3 text-right font-semibold text-gray-900">Amount</th>
                      <th className="px-6 py-3 text-left font-semibold text-gray-900">Failure Reason</th>
                      <th className="px-6 py-3 text-left font-semibold text-gray-900">Received At</th>
                      <th className="px-6 py-3 text-center font-semibold text-gray-900">Action</th>
                    </tr>
                  </thead>
                  <tbody>
                    {logs.map((log) => (
                      <tr key={log.id} className="border-b border-gray-200 hover:bg-gray-50">
                        <td className="px-6 py-3">
                          <span className={`px-3 py-1 rounded-full text-xs font-semibold ${
                            log.callback_type === 'mandate' ? 'bg-blue-100 text-blue-800' : 'bg-purple-100 text-purple-800'
                          }`}>
                            {log.callback_type}
                          </span>
                        </td>
                        <td className="px-6 py-3 font-mono text-xs text-gray-600">{log.request_id}</td>
                        <td className="px-6 py-3">{log.reference || '-'}</td>
                        <td className="px-6 py-3">
                          <span className={`px-3 py-1 rounded-full text-xs font-semibold ${
                            log.status === 'Successful' ? 'bg-green-100 text-green-800' :
                            log.status === 'Failed' ? 'bg-red-100 text-red-800' :
                            log.status === 'Insufficient Amount' ? 'bg-yellow-100 text-yellow-800' :
                            'bg-gray-100 text-gray-800'
                          }`}>
                            {log.status}
                          </span>
                        </td>
                        <td className="px-6 py-3 text-right">
                          {log.amount ? `${log.amount.toLocaleString('en-US', {minimumFractionDigits: 2, maximumFractionDigits: 2})}` : '-'}
                        </td>
                        <td className="px-6 py-3 max-w-xs truncate text-gray-600 text-xs">
                          {log.failure_reason || '-'}
                        </td>
                        <td className="px-6 py-3 text-xs text-gray-600">
                          {new Date(log.received_at).toLocaleString()}
                        </td>
                        <td className="px-6 py-3 text-center">
                          <button
                            onClick={() => {
                              setSelectedLog(log);
                              setShowModal(true);
                            }}
                            className="text-blue-600 hover:text-blue-800 font-semibold"
                          >
                            View
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* Pagination */}
              <div className="bg-gray-50 px-6 py-4 flex items-center justify-between border-t border-gray-200">
                <div className="text-sm text-gray-600">
                  Page {currentPage} of {totalPages || 1}
                </div>
                <div className="flex gap-2">
                  <button
                    onClick={() => setOffset(Math.max(0, offset - limit))}
                    disabled={offset === 0}
                    className="px-4 py-2 border border-gray-300 rounded-lg disabled:opacity-50 disabled:cursor-not-allowed hover:bg-gray-100"
                  >
                    Previous
                  </button>
                  <button
                    onClick={() => setOffset(offset + limit)}
                    disabled={offset + limit >= total}
                    className="px-4 py-2 border border-gray-300 rounded-lg disabled:opacity-50 disabled:cursor-not-allowed hover:bg-gray-100"
                  >
                    Next
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      </div>

      {/* Modal */}
      {showModal && selectedLog && (
        <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50">
          <div className="bg-white rounded-lg shadow-lg max-w-2xl w-full mx-4 max-h-96 overflow-y-auto">
            <div className="p-6 border-b border-gray-200">
              <h2 className="text-xl font-bold text-gray-900">Callback Details</h2>
            </div>
            <div className="p-6 space-y-4">
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Type</label>
                  <p className="text-gray-900">{selectedLog.callback_type}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Status</label>
                  <p className="text-gray-900">{selectedLog.status}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Request ID</label>
                  <p className="font-mono text-sm text-gray-700">{selectedLog.request_id}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Reference</label>
                  <p className="text-gray-900">{selectedLog.reference || '-'}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Amount</label>
                  <p className="text-gray-900">{selectedLog.amount || '-'}</p>
                </div>
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Transaction Reference</label>
                  <p className="text-gray-900">{selectedLog.transaction_reference || '-'}</p>
                </div>
              </div>

              {selectedLog.failure_reason && (
                <div>
                  <label className="block text-sm font-semibold text-gray-700">Failure Reason</label>
                  <p className="text-red-600">{selectedLog.failure_reason}</p>
                </div>
              )}

              <div>
                <label className="block text-sm font-semibold text-gray-700 mb-2">Raw Callback (JSON)</label>
                <pre className="bg-gray-100 p-4 rounded text-xs overflow-x-auto border border-gray-300">
                  {JSON.stringify(JSON.parse(selectedLog.raw_callback), null, 2)}
                </pre>
              </div>

              <div>
                <label className="block text-sm font-semibold text-gray-700">Received At</label>
                <p className="text-gray-900">{new Date(selectedLog.received_at).toLocaleString()}</p>
              </div>
            </div>
            <div className="p-6 border-t border-gray-200 flex justify-end">
              <button
                onClick={() => setShowModal(false)}
                className="px-6 py-2 bg-gray-300 text-gray-900 rounded-lg hover:bg-gray-400 transition"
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
