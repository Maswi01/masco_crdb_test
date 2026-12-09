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

const parseIds = (text) =>
  Array.from(new Set((text || '').split(/[\s,;]+/).map((s) => s.trim()).filter(Boolean)));

export function MandateStatus() {
  const { authToken } = useApp();
  const [mandates, setMandates] = useState([]);
  const [search, setSearch] = useState('');
  const [idsText, setIdsText] = useState('');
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

  const filtered = useMemo(() => {
    const term = search.toLowerCase();
    return (mandates || [])
      .filter((m) => m.request_id)
      .filter((m) => !term || [m.customer_name, m.check_number, m.request_id]
        .some((v) => (v || '').toString().toLowerCase().includes(term)))
      .slice(0, 100);
  }, [mandates, search]);

  const addId = (id) => {
    const ids = parseIds(idsText);
    if (!ids.includes(id)) setIdsText([...ids, id].join('\n'));
  };

  const run = async () => {
    const ids = parseIds(idsText);
    if (ids.length === 0) {
      Swal.fire({ icon: 'warning', title: 'No request IDs', text: 'Enter or select at least one request ID.' });
      return;
    }
    if (ids.length > MAX_IDS) {
      Swal.fire({ icon: 'warning', title: 'Too many IDs', text: `At most ${MAX_IDS} request IDs per lookup.` });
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
        <button type="button" onClick={() => { setResults([]); setIdsText(''); }} className="inline-flex items-center gap-2 px-3 py-2 text-sm border rounded-lg">
          <RefreshCw className="w-4 h-4" /> Clear
        </button>
      </div>
      <p className="text-sm text-gray-600 dark:text-gray-400 max-w-3xl">
        Query CRDB for the status of one or many mandates by request ID and compare it with our records. Nothing is changed locally.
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
              placeholder="Search by customer, check number or request ID"
            />
          </div>
          <div className="border rounded-lg dark:border-gray-700 max-h-[420px] overflow-y-auto bg-white dark:bg-gray-900 divide-y dark:divide-gray-800">
            {filtered.length === 0 && <div className="p-4 text-sm text-gray-500">No mandates found.</div>}
            {filtered.map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => addId(m.request_id)}
                className="w-full text-left p-3 text-sm hover:bg-indigo-50 dark:hover:bg-gray-800"
              >
                <div className="font-semibold text-gray-900 dark:text-gray-100">{m.customer_name}</div>
                <div className="text-xs text-gray-600 dark:text-gray-400">{m.request_id} · {m.status}</div>
              </button>
            ))}
          </div>
        </div>

        <div className="lg:col-span-2 space-y-4">
          <div className="bg-white dark:bg-gray-900 rounded-lg shadow p-4 space-y-3">
            <label className="block text-xs font-medium text-gray-600 dark:text-gray-300" htmlFor="status_ids">
              Request IDs (one per line or comma separated, max {MAX_IDS})
            </label>
            <textarea
              id="status_ids"
              name="status_ids"
              rows={5}
              value={idsText}
              onChange={(e) => setIdsText(e.target.value)}
              autoComplete="off"
              className="w-full px-3 py-2 border rounded-lg font-mono text-sm dark:bg-gray-800 dark:border-gray-700"
            />
            <button
              type="button"
              onClick={run}
              disabled={loading}
              className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm disabled:opacity-50"
            >
              {loading ? 'Checking...' : 'Check status'}
            </button>
          </div>

          {results.length > 0 && (
            <div className="bg-white dark:bg-gray-900 rounded-lg shadow overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="text-left text-xs uppercase text-gray-500">
                  <tr>
                    <th className="p-3">Request ID</th>
                    <th className="p-3">Our status</th>
                    <th className="p-3">CRDB status</th>
                    <th className="p-3">Result</th>
                    <th className="p-3" />
                  </tr>
                </thead>
                <tbody className="divide-y dark:divide-gray-800">
                  {results.map((r) => (
                    <React.Fragment key={r.request_id}>
                      <tr>
                        <td className="p-3 font-mono text-xs">{r.request_id}</td>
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
                              {expanded === r.request_id ? 'Hide' : 'Raw'}
                            </button>
                          )}
                        </td>
                      </tr>
                      {expanded === r.request_id && (
                        <tr>
                          <td colSpan={5} className="p-3 bg-gray-50 dark:bg-gray-800">
                            <pre className="text-xs whitespace-pre-wrap break-all">{JSON.stringify(r.crdb_response, null, 2)}</pre>
                          </td>
                        </tr>
                      )}
                    </React.Fragment>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
