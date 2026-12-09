import React, { useEffect, useMemo, useState } from 'react';
import { Search, RefreshCw } from 'lucide-react';
import Swal from 'sweetalert2';
import { fetchMandates, lookupMandateStatuses, formatApiErrorMessage } from '../api';
import { useApp } from '../context/AppContext';

const MAX_IDS = 50;

const matchBadge = {
  match: 'bg-green-100 text-green-800',
  mismatch: 'bg-red-100 text-red-800',
  unknown: 'bg-gray-100 text-gray-700',
};

export function MandateStatus() {
  const { authToken } = useApp();
  const [mandates, setMandates] = useState([]);
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState({});
  const [results, setResults] = useState([]);
  const [loading, setLoading] = useState(false);
  const [expanded, setExpanded] = useState(null);

  useEffect(() => {
    fetchMandates(authToken)
      .then((data) => setMandates(data || []))
      .catch((err) => {
        // eslint-disable-next-line no-console
        console.error('Failed to load mandates for status lookup', err);
      });
  }, [authToken]);

  // Request IDs stay internal; the UI identifies mandates by customer and check number.
  const byRequestId = useMemo(() => {
    const map = {};
    (mandates || []).forEach((m) => {
      if (m.request_id && (!map[m.request_id] || m.status === 'Active')) map[m.request_id] = m;
    });
    return map;
  }, [mandates]);

  const filtered = useMemo(() => {
    const term = search.toLowerCase();
    return (mandates || [])
      .filter((m) => m.request_id)
      .filter((m) => !term || [m.customer_name, m.check_number, m.branch_name, m.status]
        .some((v) => (v || '').toString().toLowerCase().includes(term)))
      .slice(0, 100);
  }, [mandates, search]);

  const selectedCount = Object.values(selected).filter(Boolean).length;

  const toggle = (m) => setSelected((prev) => ({ ...prev, [m.id]: !prev[m.id] }));

  const selectAllShown = () => {
    const next = { ...selected };
    filtered.slice(0, MAX_IDS).forEach((m) => { next[m.id] = true; });
    setSelected(next);
  };

  const run = async () => {
    const ids = Array.from(new Set(
      (mandates || []).filter((m) => selected[m.id] && m.request_id).map((m) => m.request_id),
    ));
    if (ids.length === 0) {
      Swal.fire({ icon: 'warning', title: 'Nothing selected', text: 'Select at least one mandate.' });
      return;
    }
    if (ids.length > MAX_IDS) {
      Swal.fire({ icon: 'warning', title: 'Too many mandates', text: `At most ${MAX_IDS} mandates per check.` });
      return;
    }
    setLoading(true);
    try {
      const data = await lookupMandateStatuses(ids, authToken);
      setResults(data?.results || []);
      setExpanded(null);
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Mandate status lookup failed', err);
      Swal.fire({ icon: 'error', title: 'Lookup failed', text: formatApiErrorMessage(err, 'Failed to look up mandate status.') });
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Mandate Status</h1>
        <div className="flex items-center gap-2">
          <button type="button" onClick={() => { setResults([]); setSelected({}); }} className="inline-flex items-center gap-2 px-3 py-2 text-sm border rounded-lg">
            <RefreshCw className="w-4 h-4" /> Clear
          </button>
          <button
            type="button"
            onClick={run}
            disabled={loading || selectedCount === 0}
            className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm disabled:opacity-50"
          >
            {loading ? 'Checking...' : `Check status${selectedCount ? ` (${selectedCount})` : ''}`}
          </button>
        </div>
      </div>
      <p className="text-sm text-gray-600 dark:text-gray-400 max-w-3xl">
        Check the status CRDB holds for one or more mandates and compare it with our records. Nothing is changed locally.
      </p>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6 items-start">
        <div className="lg:col-span-1 space-y-3">
          <div className="relative">
            <span className="absolute inset-y-0 left-0 pl-3 flex items-center text-gray-400"><Search className="w-4 h-4" /></span>
            <input
              id="status_search"
              name="status_search"
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              autoComplete="off"
              className="w-full pl-9 pr-3 py-2 border rounded-lg dark:bg-gray-800 dark:border-gray-700"
              placeholder="Search by customer, check number or branch"
            />
          </div>
          <div className="flex items-center justify-between text-xs text-gray-600 dark:text-gray-400">
            <span>{selectedCount} selected</span>
            <button type="button" onClick={selectAllShown} className="text-indigo-600">Select shown</button>
          </div>
          <div className="border rounded-lg dark:border-gray-700 max-h-105 overflow-y-auto bg-white dark:bg-gray-900 divide-y dark:divide-gray-800">
            {filtered.length === 0 && <div className="p-4 text-sm text-gray-500">No mandates found.</div>}
            {filtered.map((m) => (
              <label key={m.id} htmlFor={`status_pick_${m.id}`} className="flex items-start gap-3 p-3 text-sm cursor-pointer hover:bg-indigo-50 dark:hover:bg-gray-800">
                <input
                  id={`status_pick_${m.id}`}
                  name={`status_pick_${m.id}`}
                  type="checkbox"
                  checked={!!selected[m.id]}
                  onChange={() => toggle(m)}
                  className="mt-1"
                />
                <span>
                  <span className="block font-semibold text-gray-900 dark:text-gray-100">{m.customer_name}</span>
                  <span className="block text-xs text-gray-600 dark:text-gray-400">Check: {m.check_number || 'N/A'} · {m.status}</span>
                  <span className="block text-xs text-gray-700 dark:text-gray-300">{m.total_amount} / {m.installment_amount}</span>
                </span>
              </label>
            ))}
          </div>
        </div>

        <div className="lg:col-span-2">
          {results.length === 0 ? (
            <div className="border-2 border-dashed rounded-lg p-10 text-center text-sm text-gray-500 dark:border-gray-700">
              Select mandates, then press Check status at the top.
            </div>
          ) : (
            <div className="bg-white dark:bg-gray-900 rounded-lg shadow overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="text-left text-xs uppercase text-gray-500">
                  <tr>
                    <th className="p-3">Customer</th>
                    <th className="p-3">Check no.</th>
                    <th className="p-3">Our status</th>
                    <th className="p-3">CRDB status</th>
                    <th className="p-3">Result</th>
                    <th className="p-3" />
                  </tr>
                </thead>
                <tbody className="divide-y dark:divide-gray-800">
                  {results.map((r) => {
                    const m = byRequestId[r.request_id] || {};
                    return (
                      <React.Fragment key={r.request_id}>
                        <tr>
                          <td className="p-3">{m.customer_name || '-'}</td>
                          <td className="p-3">{m.check_number || '-'}</td>
                          <td className="p-3">{r.local_status || '-'}</td>
                          <td className="p-3">{r.crdb_status || '-'}</td>
                          <td className="p-3">
                            {r.error ? (
                              <span className="text-red-600 text-xs">{r.error}</span>
                            ) : (
                              <span className={`px-2 py-1 rounded text-xs ${matchBadge[r.match] || matchBadge.unknown}`}>{r.match}</span>
                            )}
                          </td>
                          <td className="p-3">
                            {r.crdb_response && (
                              <button type="button" className="text-xs text-indigo-600" onClick={() => setExpanded(expanded === r.request_id ? null : r.request_id)}>
                                {expanded === r.request_id ? 'Hide' : 'Details'}
                              </button>
                            )}
                          </td>
                        </tr>
                        {expanded === r.request_id && (
                          <tr>
                            <td colSpan={6} className="p-3 bg-gray-50 dark:bg-gray-800">
                              <pre className="text-xs whitespace-pre-wrap wrap-break-word">{JSON.stringify(r.crdb_response, null, 2)}</pre>
                            </td>
                          </tr>
                        )}
                      </React.Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
