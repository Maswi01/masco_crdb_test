import React, { useEffect, useState } from 'react';
import { ChevronLeft, ChevronRight, Download, RefreshCw } from 'lucide-react';
import { fetchCollectionReport } from '../api';
import { useApp } from '../context/AppContext';

const fieldClass = 'px-3 py-2 text-sm border border-gray-300 dark:border-gray-700 rounded bg-white dark:bg-gray-800 text-gray-900 dark:text-gray-100';
const toolClass = 'inline-flex items-center justify-center w-9 h-9 rounded border border-gray-300 dark:border-gray-700 text-gray-700 dark:text-gray-200 hover:bg-gray-100 dark:hover:bg-gray-800 disabled:opacity-40';
const identityColumns = [
  { key: 'serial', label: 'S/N', value: (_row, index) => index + 1 },
  { key: 'customer_name', label: 'Customer' },
  { key: 'check_number', label: 'Check No' },
  { key: 'account_number', label: 'Account Number' },
  { key: 'branch_name', label: 'Branch' },
  { key: 'mandate_id', label: 'Mandate' },
];
const exceptionIdentityColumns = [
  ...identityColumns.filter((column) => column.key !== 'check_number'),
  { key: 'request_id', label: 'Request ID' },
];
const periodColumns = [
  ['opening_arrears', 'Opening Arrears'], ['scheduled_this_month', 'Expected This Month (net)'],
  ['expected', 'Expected Including Arrears'], ['received', 'Cash Received This Period'],
  ['collected_arrears', 'Applied to Arrears'], ['collected_current', 'Applied to Current Month'],
  ['collected', 'Applied Total'], ['remaining', 'Still Unpaid'],
].map(([key, label]) => ({ key, label, money: true }));
const exceptionColumns = [
  { key: 'category', label: 'Exception', value: (row) => row.settled_late ? 'Paid after cutoff' : row.category === 'no_collection' ? 'No deduction' : 'Deducted / shortfall remains' },
  ...[
    ['opening_arrears', 'Opening Arrears'], ['installment_due', 'Scheduled This Month (net)'],
    ['total_expected', 'Total to Collect'], ['received_in_cycle', 'Cash Received This Period'],
    ['applied_to_arrears', 'Applied to Previous Arrears'], ['applied_to_installment', 'Applied to Current Installment'],
    ['shortfall', 'Shortfall at Cutoff'], ['outstanding_now', 'Outstanding Now'],
  ].map(([key, label]) => ({ key, label, money: true })),
  { key: 'consecutive_incomplete', label: 'Incomplete Cycles' },
];

function localToday() {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Africa/Dar_es_Salaam', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
}

function currentCollectionMonth() {
  const [year, month, day] = localToday().split('-').map(Number);
  return new Date(Date.UTC(year, month - 1 - (day < 19 ? 1 : 0), 1)).toISOString().slice(0, 7);
}

function periodBounds(month) {
  const [year, number] = month.split('-').map(Number);
  return { start: `${month}-19`, end: new Date(Date.UTC(year, number, 18)).toISOString().slice(0, 10) };
}

function defaultCutoff(month) {
  const { end } = periodBounds(month);
  return end < localToday() ? end : localToday();
}

function amount(value) {
  return Number(value || 0).toLocaleString('en-US', { maximumFractionDigits: 2 });
}

export function CollectionReports({ mode = 'period-collection' }) {
  const { authToken, hasPermission } = useApp();
  const exceptions = mode === 'collection-exceptions';
  const canRead = hasPermission('reports.read');
  const [month, setMonth] = useState(currentCollectionMonth);
  const [asOf, setAsOf] = useState(() => defaultCutoff(currentCollectionMonth()));
  const [report, setReport] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const [search, setSearch] = useState('');
  const [branch, setBranch] = useState('all');
  const [category, setCategory] = useState('all');
  const [includeArrears, setIncludeArrears] = useState(true);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [exporting, setExporting] = useState(false);
  const bounds = periodBounds(month);
  const visiblePeriodColumns = periodColumns.map((column) => {
    if (column.key === 'collected') {
      return { ...column, label: includeArrears ? 'Applied to Total Due' : 'Applied to Current Month' };
    }
    if (column.key === 'remaining') {
      return { ...column, label: includeArrears ? 'Still Unpaid (incl. arrears)' : 'Current Month Unpaid' };
    }
    return column;
  });
  const columns = [...(exceptions ? exceptionIdentityColumns : identityColumns), ...(exceptions ? exceptionColumns : visiblePeriodColumns)];
  const cashReceived = (report?.cash_received_by_status || [])
    .filter((entry) => branch === 'all' || String(entry.branch_id) === branch)
    .reduce((total, entry) => total + Number(entry.amount || 0), 0);
  const cashByStatus = (report?.cash_received_by_status || [])
    .filter((entry) => branch === 'all' || String(entry.branch_id) === branch)
    .reduce((totals, entry) => {
      const status = entry.status || 'Unknown';
      totals[status] = (totals[status] || 0) + Number(entry.amount || 0);
      return totals;
    }, {});

  useEffect(() => {
    if (!canRead) return;
    const controller = new AbortController();
    setLoading(true);
    setError('');
    setReport(null);
    fetchCollectionReport(authToken, mode, { month, asOf, signal: controller.signal })
      .then((result) => {
        if (!controller.signal.aborted) setReport(result);
      })
      .catch((err) => {
        if (!controller.signal.aborted) setError(err.message || 'Failed to load report');
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [authToken, mode, month, asOf, revision, canRead]);

  const branches = Array.from(new Map([
    ...(report?.rows || []).map((row) => [String(row.branch_id), row.branch_name]),
    ...(report?.cash_received_by_status || []).map((entry) => [String(entry.branch_id), entry.branch_name]),
  ]).entries())
    .sort((first, second) => first[1].localeCompare(second[1]));
  const rows = (report?.rows || []).filter((row) => {
    if (branch !== 'all' && String(row.branch_id) !== branch) return false;
    const term = search.trim().toLowerCase();
    if (term && ![row.customer_name, row.check_number, row.account_number, row.mandate_id, row.request_id].some((value) => String(value || '').toLowerCase().includes(term))) return false;
    if (!exceptions || category === 'all') return true;
    if (category === 'repeated_partial') return row.consecutive_partial >= 2;
    if (category === 'paid_late') return row.settled_late;
    return row.category === category;
  });
  const periodValue = (row, key) => {
    if (!exceptions && !includeArrears) {
      if (key === 'collected') return Number(row.collected_current || 0);
      if (key === 'remaining') {
        const remaining = Math.max(0, Number(row.scheduled_this_month || 0) - Number(row.collected_current || 0));
        return remaining < 1 ? 0 : remaining;
      }
    }
    return row[key] ?? 0;
  };
  const sum = (key) => rows.reduce((total, row) => total + Number(periodValue(row, key) || 0), 0);
  const expectedWithArrears = sum('expected');
  const expectedThisMonth = sum('scheduled_this_month');
  const expected = includeArrears ? expectedWithArrears : expectedThisMonth;
  const collected = sum('collected');
  const rate = expected > 0 ? (sum('remaining') === 0 ? 100 : collected / expected * 100) : 0;
  const pageCount = Math.max(1, Math.ceil(rows.length / pageSize));
  const currentPage = Math.min(page, pageCount);
  const visibleRows = rows.slice((currentPage - 1) * pageSize, currentPage * pageSize);
  const metrics = exceptions ? [
    ['Not Deducted', rows.filter((row) => row.category === 'no_collection').length],
    ['Deducted / Shortfall Remains', rows.filter((row) => row.category === 'partial').length],
    ['Repeated Partial', rows.filter((row) => row.consecutive_partial >= 2).length],
    ['Shortfall at Cutoff (TZS)', amount(sum('shortfall'))],
  ] : [
    ['Expected incl. arrears (TZS)', amount(expectedWithArrears)],
    ['Expected this month only (TZS)', amount(expectedThisMonth)],
    [includeArrears ? 'Applied to Due (TZS)' : 'Applied to Current Month (TZS)', amount(collected)],
    ['Cash Received (TZS)', amount(cashReceived)],
    [includeArrears ? 'Remaining (TZS)' : 'Current Month Unpaid (TZS)', amount(sum('remaining'))],
    ['Collection Rate', `${amount(rate)}%`],
  ];

  const exportReport = async () => {
    setExporting(true);
    try {
      const ExcelJS = (await import('exceljs')).default;
      const workbook = new ExcelJS.Workbook();
      const sheet = workbook.addWorksheet(exceptions ? 'Collection Exceptions' : 'Period Collection');
      sheet.columns = columns.map((column) => ({ header: column.label, key: column.key, width: column.key === 'customer_name' ? 32 : column.key === 'serial' ? 8 : 23 }));
      rows.forEach((row, rowIndex) => sheet.addRow(Object.fromEntries(columns.map((column) => [column.key, column.value ? column.value(row, rowIndex) : periodValue(row, column.key)]))));
      columns.forEach((column) => {
        if (column.money) sheet.getColumn(column.key).numFmt = '#,##0.00';
        if (column.key === 'account_number') sheet.getColumn(column.key).numFmt = '@';
      });
      sheet.getRow(1).font = { bold: true };
      sheet.views = [{ state: 'frozen', ySplit: 1 }];
      sheet.autoFilter = { from: { row: 1, column: 1 }, to: { row: rows.length + 1, column: columns.length } };
      const content = await workbook.xlsx.writeBuffer();
      const url = URL.createObjectURL(new Blob([content], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }));
      const link = document.createElement('a');
      link.href = url;
      link.download = `${mode}-${month}-as-of-${asOf}.xlsx`;
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(err.message || 'Failed to export report');
    } finally {
      setExporting(false);
    }
  };

  if (!canRead) return <div role="alert" className="text-red-700">Report access is not permitted.</div>;

  return (
    <section className="min-w-0 space-y-5 text-gray-900 dark:text-gray-100">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="text-xl font-semibold">{exceptions ? 'Collection Exceptions' : 'Period Collection Summary'}</h2>
          <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {bounds.start} to {bounds.end} <span className="mx-2">|</span> As of {asOf}
            {report && <span className="ml-3 font-medium text-emerald-700 dark:text-emerald-400">{report.provisional ? 'In progress' : 'Closed cycle'}</span>}
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-2">
          <label className="grid gap-1 text-xs text-gray-600 dark:text-gray-300">Collection month
            <input type="month" aria-label="Collection month" value={month} max={currentCollectionMonth()} className={fieldClass}
              onChange={(event) => { if (event.target.value) { setMonth(event.target.value); setAsOf(defaultCutoff(event.target.value)); setPage(1); } }} />
          </label>
          <label className="grid gap-1 text-xs text-gray-600 dark:text-gray-300">As of
            <input type="date" aria-label="As of" value={asOf} min={bounds.start} max={defaultCutoff(month)} className={fieldClass}
              onChange={(event) => { if (event.target.value) { setAsOf(event.target.value); setPage(1); } }} />
          </label>
          <button type="button" title="Refresh report" aria-label="Refresh report" className={toolClass} disabled={loading} onClick={() => setRevision((value) => value + 1)}>
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
          </button>
          <button type="button" title="Export Excel" aria-label="Export Excel" className={toolClass} disabled={loading || exporting || !rows.length} onClick={exportReport}>
            <Download className="h-4 w-4" />
          </button>
        </div>
      </header>

      <div className={`grid grid-cols-2 gap-x-6 gap-y-4 border-y border-gray-200 py-4 dark:border-gray-700 ${exceptions ? 'xl:grid-cols-4' : 'xl:grid-cols-6'}`}>
        {metrics.map(([label, value]) => <div key={label} className="min-w-0">
          <div className="text-xs text-gray-500 dark:text-gray-400">{label}</div>
          <div className="mt-1 wrap-break-word text-lg font-semibold tabular-nums">{loading ? '-' : value}</div>
        </div>)}
      </div>

      {exceptions && <p className="text-xs text-gray-500 dark:text-gray-400">Amounts already deducted above earlier scheduled installments reduce Scheduled This Month. Total to Collect = Opening Arrears + Scheduled This Month (net). Cash is applied to arrears first. Shortfalls below TZS 1 are excluded.</p>}

      {!exceptions && <div className="flex flex-wrap gap-x-6 gap-y-2 text-xs text-gray-600 dark:text-gray-300">
        <span>Opening arrears shown separately: <strong>{amount(sum('opening_arrears'))}</strong></span>
      </div>}

      {!exceptions && <label className="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-200">
        <input type="checkbox" checked={includeArrears} onChange={(event) => setIncludeArrears(event.target.checked)} />
        Include opening arrears in applied, unpaid, and collection-rate totals
      </label>}

      {!exceptions && <div className="flex flex-wrap items-baseline gap-x-4 gap-y-2 border-l-2 border-emerald-500 pl-3 text-xs text-gray-600 dark:text-gray-300">
        <span>Cash received includes successful payments on every mandate status; expected dues include Active mandates only.</span>
        {Object.entries(cashByStatus).map(([status, value]) => <span key={status}>{status}: <strong>{amount(value)}</strong></span>)}
      </div>}

      <div className="flex flex-wrap items-center gap-2">
        <input type="search" aria-label="Search customers" placeholder={exceptions ? 'Name, account, mandate or request ID' : 'Name, check no, account or mandate'} value={search}
          onChange={(event) => { setSearch(event.target.value); setPage(1); }} className={`${fieldClass} w-full sm:w-80`} />
        <select aria-label="Branch" value={branch} onChange={(event) => { setBranch(event.target.value); setPage(1); }} className={`${fieldClass} max-w-full`}>
          <option value="all">All branches</option>
          {branches.map(([id, name]) => <option key={id} value={id}>{name || 'Unassigned'}</option>)}
        </select>
        {exceptions && <select aria-label="Exception category" value={category} onChange={(event) => { setCategory(event.target.value); setPage(1); }} className={`${fieldClass} max-w-full`}>
          <option value="all">All exceptions</option>
          <option value="no_collection">Not deducted</option>
          <option value="partial">Deducted / shortfall remains</option>
          <option value="repeated_partial">Repeated partial</option>
          <option value="paid_late">Paid late</option>
        </select>}
        <span className="ml-auto text-xs text-gray-500">{rows.length} mandates</span>
      </div>

      {error && <div role="alert" className="rounded border border-red-200 bg-red-50 p-3 text-sm text-red-800">{error}</div>}
      <div className="max-w-full overflow-x-auto border border-gray-200 dark:border-gray-700" aria-busy={loading}>
        <table className="min-w-full border-collapse text-xs">
          <thead className="bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-200">
            <tr>{columns.map((column) => <th key={column.key} scope="col" className={`border-b border-gray-200 px-3 py-3 dark:border-gray-700 ${column.money ? 'text-right' : 'text-left'} whitespace-nowrap`}>{column.label}</th>)}</tr>
          </thead>
          <tbody className="bg-white dark:bg-gray-900">
            {loading ? <tr><td colSpan={columns.length} className="px-3 py-12 text-center text-gray-500">Loading report...</td></tr> :
              visibleRows.length === 0 ? <tr><td colSpan={columns.length} className="px-3 py-12 text-center text-gray-500">{error ? 'Report unavailable.' : 'No matching mandates.'}</td></tr> :
                visibleRows.map((row, rowIndex) => <tr key={row.mandate_id} className="hover:bg-gray-50 dark:hover:bg-gray-800/50">
                  {columns.map((column) => <td key={column.key} className={`whitespace-nowrap border-b border-gray-100 px-3 py-3 dark:border-gray-800 ${column.money ? 'text-right tabular-nums' : 'text-left'} ${column.key === 'account_number' ? 'font-mono' : ''} ${['shortfall', 'remaining'].includes(column.key) && row[column.key] > 0 ? 'font-semibold text-amber-700 dark:text-amber-400' : ''}`}>
                    {column.money ? amount(periodValue(row, column.key)) : column.value ? column.value(row, (currentPage - 1) * pageSize + rowIndex) : row[column.key] || '-'}
                  </td>)}
                </tr>)}
          </tbody>
          {!loading && rows.length > 0 && <tfoot className="bg-gray-100 font-semibold dark:bg-gray-800">
            <tr>{columns.map((column, index) => <td key={column.key} className={`whitespace-nowrap px-3 py-3 ${column.money ? 'text-right tabular-nums' : 'text-left'}`}>
              {column.key === 'serial' ? '' : index === 1 ? 'Totals' : column.money ? amount(sum(column.key)) : ''}
            </td>)}</tr>
          </tfoot>}
        </table>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-gray-500">
        <span>Page {currentPage} of {pageCount}</span>
        <div className="flex items-center gap-2">
          <select aria-label="Rows per page" value={pageSize} onChange={(event) => { setPageSize(Number(event.target.value)); setPage(1); }} className={fieldClass}>
            {[25, 50, 100].map((size) => <option key={size} value={size}>{size} rows</option>)}
          </select>
          <button type="button" title="Previous page" aria-label="Previous page" className={toolClass} disabled={currentPage <= 1} onClick={() => setPage(currentPage - 1)}><ChevronLeft className="h-4 w-4" /></button>
          <button type="button" title="Next page" aria-label="Next page" className={toolClass} disabled={currentPage >= pageCount} onClick={() => setPage(currentPage + 1)}><ChevronRight className="h-4 w-4" /></button>
        </div>
      </div>
    </section>
  );
}