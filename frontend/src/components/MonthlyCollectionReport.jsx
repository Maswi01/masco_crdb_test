import React, { useEffect, useMemo, useState } from 'react';
import { Check } from 'lucide-react';
import { fetchMonthlyCollection, fetchBranches } from '../api';
import { useApp } from '../context/AppContext';

const MONTH_LABELS = [
  'JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN',
  'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC',
];
const MONTH_LONG = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
];

function formatMonthLabel(ym) {
  const [y, m] = ym.split('-');
  const idx = Math.max(0, Math.min(11, Number(m) - 1));
  return `${MONTH_LABELS[idx]}-${y}`;
}

function formatCohortTitle(ym) {
  const [y, m] = ym.split('-');
  const idx = Math.max(0, Math.min(11, Number(m) - 1));
  return `${MONTH_LONG[idx]} ${y}`;
}

function defaultFromMonth() {
  const d = new Date();
  d.setMonth(d.getMonth() - 22);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

function defaultToMonth() {
  const d = new Date();
  d.setMonth(d.getMonth() + 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

function formatAmount(n) {
  const v = Number(n || 0);
  if (!v) return '';
  return v.toLocaleString('en-US', { maximumFractionDigits: 0 });
}

function CohortTable({ cohort, filterRow }) {
  const rows = (cohort.rows || []).filter(filterRow);
  if (rows.length === 0) return null;
  const labels = cohort.month_labels || [];

  // Per-row + grand totals
  const rowTotals = rows.map((row) => {
    const totalPaid = (row.months || []).reduce((s, m) => s + Number(m.paid || 0), 0);
    const totalAmount = Number(row.total_amount || 0);
    return {
      totalPaid,
      totalAmount,
      balance: Math.max(0, totalAmount - totalPaid),
    };
  });
  const monthPaidTotals = labels.map((label) =>
    rows.reduce((s, row) => {
      const m = (row.months || []).find((x) => x.month === label);
      return s + Number(m?.paid || 0);
    }, 0),
  );
  const monthOutTotals = labels.map((label) =>
    rows.reduce((s, row) => {
      const m = (row.months || []).find((x) => x.month === label);
      if (!m) return s;
      const expected = Number(m.expected || 0);
      const paid = Number(m.paid || 0);
      const outstanding = Number(
        m.outstanding !== undefined ? m.outstanding : Math.max(0, expected - paid),
      );
      return s + outstanding;
    }, 0),
  );
  const grandPaid = rowTotals.reduce((s, r) => s + r.totalPaid, 0);
  const grandAmount = rowTotals.reduce((s, r) => s + r.totalAmount, 0);
  const grandBalance = rowTotals.reduce((s, r) => s + r.balance, 0);

  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between">
        <h3 className="text-base font-semibold text-gray-900 dark:text-gray-100">
          {formatCohortTitle(cohort.month)}
        </h3>
        <span className="text-xs text-gray-500 dark:text-gray-400">
          {rows.length} customer{rows.length === 1 ? '' : 's'}
        </span>
      </div>
      <div className="overflow-x-auto border border-gray-200 dark:border-gray-700 rounded bg-white dark:bg-gray-900">
        <table className="text-xs border-collapse min-w-full">
          <thead>
            <tr className="bg-slate-100 dark:bg-slate-800 text-gray-700 dark:text-gray-200">
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-left">S/N</th>
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-left min-w-45">Name</th>
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-left">Check No</th>
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-left">Branch</th>
              {labels.map((m) => (
                <th key={m} colSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-center bg-emerald-600 text-white">
                  {formatMonthLabel(m)}
                </th>
              ))}
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right bg-indigo-600 text-white">Total Paid</th>
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right bg-indigo-600 text-white">Total Amount</th>
              <th rowSpan={2} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right bg-indigo-600 text-white">Balance</th>
            </tr>
            <tr className="bg-slate-50 dark:bg-slate-800/60 text-gray-700 dark:text-gray-200">
              {labels.map((m) => (
                <React.Fragment key={m}>
                  <th className="px-2 py-1 border border-gray-200 dark:border-gray-700 text-center font-semibold bg-emerald-100 dark:bg-emerald-900/40">Paid</th>
                  <th className="px-2 py-1 border border-gray-200 dark:border-gray-700 text-center font-semibold bg-emerald-100 dark:bg-emerald-900/40">Out</th>
                </React.Fragment>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, idx) => {
              const monthMap = new Map((row.months || []).map((m) => [m.month, m]));
              const totals = rowTotals[idx];
              const status = (row.status || '').toString();
              const isCancelled = /cancel/i.test(status);
              const isLiquidated = /liquidat/i.test(status);
              const rowTint = isCancelled
                ? 'bg-rose-50/60 dark:bg-rose-900/10'
                : isLiquidated
                ? 'bg-sky-50/60 dark:bg-sky-900/10'
                : '';
              return (
                <tr key={row.mandate_id} className={`hover:bg-indigo-50/40 dark:hover:bg-indigo-900/20 ${rowTint}`}>
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 text-center">{idx + 1}</td>
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 font-medium text-gray-900 dark:text-gray-100 whitespace-nowrap">
                    <div className="flex items-center gap-2">
                      <span>{row.customer_name || '-'}</span>
                      {(isCancelled || isLiquidated) && (
                        <span className={`px-1.5 py-0.5 text-[10px] rounded font-semibold uppercase ${
                          isCancelled
                            ? 'bg-rose-200 text-rose-800 dark:bg-rose-900/40 dark:text-rose-200'
                            : 'bg-sky-200 text-sky-800 dark:bg-sky-900/40 dark:text-sky-200'
                        }`}>
                          {status}
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 whitespace-nowrap text-gray-700 dark:text-gray-200">
                    {row.check_number || '-'}
                  </td>
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 whitespace-nowrap text-gray-700 dark:text-gray-200">
                    {row.branch_name || '-'}
                  </td>
                  {labels.map((label) => {
                    const m = monthMap.get(label);
                    if (!m) {
                      return (
                        <React.Fragment key={label}>
                          <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 bg-gray-50 dark:bg-gray-800/30"></td>
                          <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 bg-gray-50 dark:bg-gray-800/30"></td>
                        </React.Fragment>
                      );
                    }
                    const expected = Number(m.expected || 0);
                    const paid = Number(m.paid || 0);
                    const outstanding = Number(
                      m.outstanding !== undefined ? m.outstanding : Math.max(0, expected - paid),
                    );
                    const fullyPaid = isCancelled ? paid > 0 : expected > 0 && outstanding <= 0.5;
                    const partiallyPaid = !fullyPaid && paid > 0;

                    return (
                      <React.Fragment key={label}>
                        <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap text-gray-900 dark:text-gray-100">
                          {paid > 0 ? formatAmount(paid) : ''}
                        </td>
                        <td className={`px-2 py-1.5 border border-gray-200 dark:border-gray-700 text-center whitespace-nowrap ${
                          fullyPaid ? 'bg-emerald-50 dark:bg-emerald-900/20' :
                          partiallyPaid ? 'bg-amber-100 dark:bg-amber-900/30 text-amber-900 dark:text-amber-200 font-semibold' :
                          'text-gray-700 dark:text-gray-200'
                        }`}>
                          {fullyPaid ? (
                            <Check className="inline w-4 h-4 text-emerald-600" />
                          ) : outstanding > 0 ? (
                            formatAmount(outstanding)
                          ) : ''}
                        </td>
                      </React.Fragment>
                    );
                  })}
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap font-medium text-gray-900 dark:text-gray-100">
                    {formatAmount(totals.totalPaid)}
                  </td>
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap font-medium text-gray-900 dark:text-gray-100">
                    {formatAmount(totals.totalAmount)}
                  </td>
                  <td className="px-2 py-1.5 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap font-medium text-gray-900 dark:text-gray-100">
                    {totals.balance <= 0 && totals.totalAmount > 0 ? (
                      <span className="text-emerald-600 dark:text-emerald-400 font-bold" title="Fully settled">✓✓</span>
                    ) : (
                      formatAmount(totals.balance)
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
          <tfoot>
            <tr className="bg-slate-100 dark:bg-slate-800 text-gray-900 dark:text-gray-100 font-semibold">
              <td colSpan={4} className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right">Totals</td>
              {labels.map((label, i) => (
                <React.Fragment key={label}>
                  <td className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap">
                    {monthPaidTotals[i] > 0 ? formatAmount(monthPaidTotals[i]) : ''}
                  </td>
                  <td className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap">
                    {monthOutTotals[i] > 0 ? formatAmount(monthOutTotals[i]) : ''}
                  </td>
                </React.Fragment>
              ))}
              <td className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap">
                {formatAmount(grandPaid)}
              </td>
              <td className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap">
                {formatAmount(grandAmount)}
              </td>
              <td className="px-2 py-2 border border-gray-200 dark:border-gray-700 text-right whitespace-nowrap">
                {formatAmount(grandBalance)}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    </div>
  );
}

export function MonthlyCollectionReport() {
  const { authToken, user } = useApp();
  const [fromMonth, setFromMonth] = useState(defaultFromMonth());
  const [toMonth, setToMonth] = useState(defaultToMonth());
  const [cohorts, setCohorts] = useState([]);
  const [branches, setBranches] = useState([]);
  const [branchFilter, setBranchFilter] = useState('all');
  const [searchTerm, setSearchTerm] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const userHasAllBranches = user?.has_all_branches === true;
  const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];
  const userBranchName = (user?.branchName || user?.branch_name || '').toString();

  const load = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetchMonthlyCollection(authToken, { from: fromMonth, to: toMonth });
      setCohorts(res?.cohorts || []);
    } catch (err) {
      setError(err?.message || 'Failed to load monthly collection report');
      setCohorts([]);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    let mounted = true;
    (async () => {
      try {
        const b = await fetchBranches(authToken);
        if (mounted) setBranches(b || []);
      } catch (_err) {
        // ignore
      }
    })();
    return () => { mounted = false; };
  }, [authToken]);

  const allowedBranchNames = useMemo(() => {
    if (userHasAllBranches) return null;
    if (userBranchIds.length > 0) {
      const idToName = new Map();
      (branches || []).forEach((b) => {
        const name = b.branch_name || b.branchName || b.branch;
        if (name) idToName.set(String(b.id), name.toString());
      });
      return new Set(
        userBranchIds.map((id) => idToName.get(String(id))).filter(Boolean),
      );
    }
    if (userBranchName) return new Set([userBranchName]);
    return new Set();
  }, [branches, userHasAllBranches, userBranchIds, userBranchName]);

  const branchOptions = useMemo(() => {
    const names = (branches || [])
      .map((b) => (b.branch_name || b.branchName || b.branch || '').toString())
      .filter(Boolean);
    let all = Array.from(new Set(names)).sort();
    if (allowedBranchNames instanceof Set) {
      all = all.filter((n) => allowedBranchNames.has(n));
    }
    return all;
  }, [branches, allowedBranchNames]);

  const filterRow = (row) => {
    const branchName = (row.branch_name || '').toString();
    if (allowedBranchNames instanceof Set && !allowedBranchNames.has(branchName)) {
      return false;
    }
    if (branchFilter !== 'all' && branchName !== branchFilter) return false;
    const term = searchTerm.trim().toLowerCase();
    if (!term) return true;
    return (
      (row.customer_name || '').toLowerCase().includes(term) ||
      (row.check_number || '').toLowerCase().includes(term) ||
      (row.loan_id || '').toLowerCase().includes(term)
    );
  };

  const totalRows = useMemo(
    () => (cohorts || []).reduce((acc, c) => acc + (c.rows || []).filter(filterRow).length, 0),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [cohorts, branchFilter, searchTerm, allowedBranchNames],
  );

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold text-gray-900 dark:text-gray-100">
            Monthly-wise Collection Report
          </h2>
          <p className="text-sm text-gray-500 dark:text-gray-400">
            One table per cohort (loan start month). Each row shows the customer's full installment
            schedule and what has been paid.
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-2">
          <div>
            <label className="block text-xs text-gray-600 dark:text-gray-300 mb-1">Cohort from</label>
            <input
              type="month"
              value={fromMonth}
              onChange={(e) => setFromMonth(e.target.value)}
              className="px-2 py-1.5 text-sm border border-gray-300 dark:border-gray-700 rounded bg-white dark:bg-gray-800 text-gray-900 dark:text-gray-100"
            />
          </div>
          <div>
            <label className="block text-xs text-gray-600 dark:text-gray-300 mb-1">Cohort to</label>
            <input
              type="month"
              value={toMonth}
              onChange={(e) => setToMonth(e.target.value)}
              className="px-2 py-1.5 text-sm border border-gray-300 dark:border-gray-700 rounded bg-white dark:bg-gray-800 text-gray-900 dark:text-gray-100"
            />
          </div>
          <button
            type="button"
            onClick={load}
            disabled={loading}
            className="px-3 py-1.5 text-sm bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white rounded"
          >
            {loading ? 'Loading…' : 'Apply'}
          </button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <input
          type="search"
          placeholder="Search by name, check no, loan ID…"
          value={searchTerm}
          onChange={(e) => setSearchTerm(e.target.value)}
          className="px-3 py-1.5 text-sm border border-gray-300 dark:border-gray-700 rounded bg-white dark:bg-gray-800 text-gray-900 dark:text-gray-100 min-w-65"
        />
        <select
          value={branchFilter}
          onChange={(e) => setBranchFilter(e.target.value)}
          className="px-2 py-1.5 text-sm border border-gray-300 dark:border-gray-700 rounded bg-white dark:bg-gray-800 text-gray-900 dark:text-gray-100"
        >
          <option value="all">All branches</option>
          {branchOptions.map((b) => (
            <option key={b} value={b}>{b}</option>
          ))}
        </select>
        <span className="text-xs text-gray-500 dark:text-gray-400 ml-auto">
          {totalRows} customer{totalRows === 1 ? '' : 's'} across {cohorts.length} cohort{cohorts.length === 1 ? '' : 's'}
        </span>
      </div>

      {error && (
        <div className="px-3 py-2 text-sm text-red-700 bg-red-50 border border-red-200 rounded">
          {error}
        </div>
      )}

      {!loading && totalRows === 0 && !error && (
        <div className="px-3 py-6 text-center text-gray-500 dark:text-gray-400 border border-dashed border-gray-300 dark:border-gray-700 rounded">
          No mandates in this range.
        </div>
      )}

      <div className="space-y-8">
        {cohorts.map((c) => (
          <CohortTable key={c.month} cohort={c} filterRow={filterRow} />
        ))}
      </div>
    </div>
  );
}

export default MonthlyCollectionReport;
