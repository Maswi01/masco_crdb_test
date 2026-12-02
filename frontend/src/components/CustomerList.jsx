import React, { useEffect, useState, useMemo } from 'react';
import { Users, Phone, Building2, CreditCard, UserPlus, Search, Edit } from 'lucide-react';
import { fetchCustomers, fetchBranches, isUserBusy } from '../api';
import { useApp } from '../context/AppContext';
import Swal from 'sweetalert2';

export function CustomerList() {
  const { setCurrentPage, user, authToken, getViewState, updateViewState, hasPermission } = useApp();
  const viewState = getViewState('customers');
  const { search = '', page = 1, pageSize = 20, branchFilter = 'all', dateFrom = '', dateTo = '' } = viewState;
  const formatDate = (date) => {
    const year = date.getFullYear();
    const month = `${date.getMonth() + 1}`.padStart(2, '0');
    const day = `${date.getDate()}`.padStart(2, '0');
    return `${year}-${month}-${day}`;
  };
  const today = useMemo(() => new Date(), []);
  const todayIso = useMemo(() => formatDate(today), [today]);
  const monthStartIso = useMemo(() => formatDate(new Date(today.getFullYear(), today.getMonth(), 1)), [today]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [response, setResponse] = useState({ data: [], page: 1, page_size: 20, total: 0, total_pages: 1 });
  const [allTimeTotal, setAllTimeTotal] = useState(0);
  const [branches, setBranches] = useState([]);

  useEffect(() => {
    let mounted = true;
    const load = async (silent = false) => {
      if (!silent) setLoading(true);
      setError('');
      try {
        const result = await fetchCustomers(authToken, {
          page,
          pageSize,
          search,
          branchId: branchFilter !== 'all' ? branchFilter : undefined,
          createdFrom: dateFrom || undefined,
          createdTo: dateTo || undefined,
        });
        if (!mounted) return;
        // Handle both paginated response (with data/page/total) and legacy array response
        if (result && typeof result === 'object') {
          if (Array.isArray(result)) {
            setResponse({ data: result, page: 1, page_size: result.length, total: result.length, total_pages: 1 });
          } else {
            setResponse(result);
          }
        } else {
          setResponse({ data: [], page: 1, page_size: 20, total: 0, total_pages: 1 });
        }
      } catch (err) {
        console.error(err);
        if (mounted) setError('Failed to load customers');
      } finally {
        if (mounted && !silent) setLoading(false);
      }
    };
    load();
    // Background auto-refresh every 10 seconds (silent; paused while typing)
    const interval = setInterval(() => { if (!isUserBusy()) load(true); }, 10000);
    return () => {
      mounted = false;
      clearInterval(interval);
    };
  }, [authToken, page, pageSize, search, branchFilter, dateFrom, dateTo]);

  useEffect(() => {
    let mounted = true;
    const loadAllTimeTotal = async () => {
      try {
        const result = await fetchCustomers(authToken, {
          page: 1,
          pageSize: 1,
          search,
          branchId: branchFilter !== 'all' ? branchFilter : undefined,
        });
        if (!mounted) return;
        if (result && typeof result === 'object' && !Array.isArray(result)) {
          setAllTimeTotal(Number(result.total) || 0);
          return;
        }
        if (Array.isArray(result)) {
          setAllTimeTotal(result.length);
          return;
        }
        setAllTimeTotal(0);
      } catch (_err) {
        if (mounted) setAllTimeTotal(0);
      }
    };

    loadAllTimeTotal();
    return () => {
      mounted = false;
    };
  }, [authToken, search, branchFilter]);

  // Load branches for filtering
  useEffect(() => {
    let mounted = true;
    const loadBranches = async () => {
      try {
        const data = await fetchBranches(authToken);
        if (!mounted) return;
        setBranches(data || []);
      } catch (err) {
        console.error('Failed to load branches', err);
      }
    };
    loadBranches();
    return () => {
      mounted = false;
    };
  }, [authToken]);

  const userBranchName = user?.branchName || user?.branch_name || user?.branch;
  const userBranchId = user?.branchId || user?.branch_id;
  const userHasAllBranches = user?.has_all_branches === true;
  const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];

  // Determine allowed branch ids based on user's access
  const allowedBranchIds = useMemo(() => {
    if (userHasAllBranches) return null; // null = unrestricted
    if (userBranchIds.length > 0) return new Set(userBranchIds.map((id) => String(id)));
    if (userBranchId) return new Set([String(userBranchId)]);
    return new Set();
  }, [userHasAllBranches, userBranchIds, userBranchId]);

  // Branch options for dropdown
  const branchOptions = useMemo(() => {
    const items = (branches || []).map((b) => ({
      id: String(b.id),
      name: (b.branch_name || b.branchName || b.branch || '').toString(),
    })).filter((b) => b.id && b.name);

    if (allowedBranchIds instanceof Set) {
      return items.filter((b) => allowedBranchIds.has(b.id));
    }

    return items;
  }, [branches, allowedBranchIds]);

  const summaryPeriodLabel = useMemo(() => {
    if (dateFrom === todayIso && dateTo === todayIso) return 'Showing: Today';
    if (dateFrom === monthStartIso && dateTo === todayIso) return 'Showing: This Month';
    if (!dateFrom && !dateTo) return 'Showing: All Time';
    if (dateFrom && dateTo) return `Showing: ${dateFrom} to ${dateTo}`;
    if (dateFrom) return `Showing: From ${dateFrom}`;
    return `Showing: Up to ${dateTo}`;
  }, [dateFrom, dateTo, todayIso, monthStartIso]);

  const visibleCustomers = response.data || [];

  const handleEdit = (customer) => {
    // Pass customer data to registration page for editing
    setCurrentPage('registerCustomer', { editCustomer: customer });
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <Users className="w-8 h-8 text-indigo-600" />
          <div>
            <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Customers</h1>
            <p className="text-gray-600 dark:text-gray-400 text-sm">List and register mandate customers.</p>
          </div>
        </div>
        {hasPermission('customers.create') && (
          <button
            type="button"
            onClick={() => setCurrentPage('registerCustomer')}
            className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold hover:bg-indigo-700"
          >
            <UserPlus className="w-4 h-4" />
            Register customer
          </button>
        )}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div className="rounded-xl border border-indigo-100 dark:border-indigo-900/60 bg-gradient-to-r from-indigo-50 to-blue-50 dark:from-indigo-950/30 dark:to-blue-950/20 p-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-xs font-semibold uppercase tracking-wide text-indigo-700 dark:text-indigo-300">Summary</p>
              <h2 className="text-sm text-gray-600 dark:text-gray-300">New Customers</h2>
              <p className="text-xs text-indigo-600/80 dark:text-indigo-300/80 mt-1">{summaryPeriodLabel}</p>
            </div>
            <div className="text-right">
              <div className="text-3xl font-bold text-indigo-700 dark:text-indigo-300">{response.total}</div>
              <div className="text-xs text-gray-500 dark:text-gray-400">Matches current period</div>
            </div>
          </div>
        </div>

        <div className="rounded-xl border border-emerald-100 dark:border-emerald-900/60 bg-gradient-to-r from-emerald-50 to-teal-50 dark:from-emerald-950/30 dark:to-teal-950/20 p-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <p className="text-xs font-semibold uppercase tracking-wide text-emerald-700 dark:text-emerald-300">Overview</p>
              <h2 className="text-sm text-gray-600 dark:text-gray-300">Total Customers</h2>
              <p className="text-xs text-emerald-600/80 dark:text-emerald-300/80 mt-1">Showing: All Time</p>
            </div>
            <div className="text-right">
              <div className="text-3xl font-bold text-emerald-700 dark:text-emerald-300">{allTimeTotal}</div>
              <div className="text-xs text-gray-500 dark:text-gray-400">Not date-filtered</div>
            </div>
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-end gap-4">
        <div className="flex-1 min-w-[200px]">
          <label htmlFor="customerlist_search" className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1">
            Search
          </label>
          <div className="relative">
            <span className="absolute inset-y-0 left-0 pl-3 flex items-center text-gray-400">
              <Search className="w-4 h-4" />
            </span>
            <input
              id="customerlist_search"
              name="searchCustomers"
              type="text"
              value={search}
              onChange={(e) => updateViewState('customers', { search: e.target.value, page: 1 })}
              autoComplete="off"
              spellCheck="false"
              onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
              className="w-full pl-9 pr-3 py-2 border rounded-lg text-sm dark:bg-gray-800 dark:border-gray-700"
              placeholder="Search by name, account, check or phone"
            />
          </div>
        </div>
        
        {(userHasAllBranches || userBranchIds.length > 0) && (
          <div className="min-w-[180px]">
            <label htmlFor="customerlist_branch_filter" className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1">
              Branch
            </label>
            <select
              id="customerlist_branch_filter"
              name="branchFilter"
              value={branchFilter}
              onChange={(e) => updateViewState('customers', { branchFilter: e.target.value, page: 1 })}
              className="w-full px-3 py-2 border rounded-lg text-sm dark:bg-gray-800 dark:border-gray-700"
            >
              <option value="all">All branches</option>
              {branchOptions.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </select>
          </div>
        )}

        <div className="min-w-[180px]">
          <label htmlFor="customerlist_date_from" className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1">
            Registered From
          </label>
          <input
            id="customerlist_date_from"
            type="date"
            value={dateFrom}
            onChange={(e) => updateViewState('customers', { dateFrom: e.target.value, page: 1 })}
            className="w-full px-3 py-2 border rounded-lg text-sm dark:bg-gray-800 dark:border-gray-700"
          />
        </div>

        <div className="min-w-[180px]">
          <label htmlFor="customerlist_date_to" className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1">
            Registered To
          </label>
          <input
            id="customerlist_date_to"
            type="date"
            value={dateTo}
            onChange={(e) => updateViewState('customers', { dateTo: e.target.value, page: 1 })}
            className="w-full px-3 py-2 border rounded-lg text-sm dark:bg-gray-800 dark:border-gray-700"
          />
        </div>

        <div className="flex items-center gap-2 pb-0.5">
          <button
            type="button"
            onClick={() => updateViewState('customers', { dateFrom: todayIso, dateTo: todayIso, page: 1 })}
            className="px-3 py-2 text-xs font-semibold border rounded-lg text-indigo-700 border-indigo-300 hover:bg-indigo-50 dark:text-indigo-300 dark:border-indigo-700 dark:hover:bg-indigo-900/30"
          >
            Today
          </button>
          <button
            type="button"
            onClick={() => updateViewState('customers', { dateFrom: monthStartIso, dateTo: todayIso, page: 1 })}
            className="px-3 py-2 text-xs font-semibold border rounded-lg text-indigo-700 border-indigo-300 hover:bg-indigo-50 dark:text-indigo-300 dark:border-indigo-700 dark:hover:bg-indigo-900/30"
          >
            This Month
          </button>
        </div>
      </div>

      <div className="bg-white dark:bg-gray-800 rounded-lg shadow overflow-x-auto">
        <div className="px-4 pt-4 text-xs text-gray-500 dark:text-gray-400">
          Table is filtered by selected period, branch, and search.
        </div>
        {loading && (
          <div className="p-4 text-sm text-gray-500 dark:text-gray-400">Loading customers...</div>
        )}
        {error && !loading && (
          <div className="p-4 text-sm text-red-600 dark:text-red-400">{error}</div>
        )}
        <table className="w-full min-w-[900px]">
          <thead className="bg-gray-50 dark:bg-gray-700">
            <tr>
              <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">S/N</th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">Customer</th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">Account</th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">Branch</th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">Check Number</th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">Phone</th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">Actions</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-200 dark:divide-gray-700">
            {visibleCustomers.map((c, index) => (
              <tr key={c.id}>
                <td className="px-4 py-4 text-sm text-gray-700 dark:text-gray-200">{(page - 1) * pageSize + index + 1}</td>
                <td className="px-6 py-4 text-sm">
                  <div className="font-semibold text-gray-900 dark:text-gray-100">
                    {(c.firstName || c.first_name) && `${c.firstName || c.first_name} `}
                    {(c.middleName || c.middle_name) && `${c.middleName || c.middle_name} `}
                    {c.surname}
                  </div>
                </td>
                <td className="px-6 py-4 text-sm">
                  <span className="inline-flex items-center gap-1 text-gray-700 dark:text-gray-200">
                    <CreditCard className="w-3 h-3" />
                    {c.accountNumber || c.account_number}
                  </span>
                </td>
                <td className="px-6 py-4 text-sm">
                  <span className="inline-flex items-center gap-1 text-gray-700 dark:text-gray-200">
                    <Building2 className="w-3 h-3" />
                    {c.branchName || c.branch_name || c.branch}
                  </span>
                </td>
                <td className="px-6 py-4 text-sm">{c.checkNumber || c.check_number}</td>
                <td className="px-6 py-4 text-sm">
                  <span className="inline-flex items-center gap-1 text-gray-700 dark:text-gray-200">
                    <Phone className="w-3 h-3" />
                    {c.phoneNumber || c.phone_number || c.phone}
                  </span>
                </td>
                <td className="px-6 py-4 text-sm">
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => handleEdit(c)}
                      className="p-1 text-blue-600 hover:bg-blue-50 dark:hover:bg-gray-700 rounded"
                      title="Edit"
                    >
                      <Edit className="w-4 h-4" />
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="flex items-center justify-between py-4">
        <div className="text-sm text-gray-600 dark:text-gray-400">
          {response.total > 0 ? (
            <>
              Showing {(page - 1) * pageSize + 1} to {Math.min(page * pageSize, response.total)} of {response.total} customers
            </>
          ) : (
            'No customers'
          )}
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => updateViewState('customers', { page: page - 1 })}
            className="px-3 py-2 text-sm font-medium border rounded-lg disabled:opacity-50 disabled:cursor-not-allowed dark:border-gray-600"
          >
            Previous
          </button>
          <span className="text-sm font-medium text-gray-700 dark:text-gray-300">
            Page {page} of {response.total_pages}
          </span>
          <button
            type="button"
            disabled={page >= response.total_pages}
            onClick={() => updateViewState('customers', { page: page + 1 })}
            className="px-3 py-2 text-sm font-medium border rounded-lg disabled:opacity-50 disabled:cursor-not-allowed dark:border-gray-600"
          >
            Next
          </button>
        </div>
      </div>
    </div>
  );
}
