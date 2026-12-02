import React, { useEffect, useMemo, useState } from 'react';
import { FileText, CheckCircle, DollarSign, TrendingUp, PieChart, XCircle, Clock, AlertCircle, Calendar } from 'lucide-react';
import { useApp } from '../context/AppContext';
import { fetchMandates, fetchPayments, fetchBranches, isUserBusy } from '../api';

export function Dashboard() {
  const { user, authToken } = useApp();
  const [mandates, setMandates] = useState([]);
  const [payments, setPayments] = useState([]);
  const [branches, setBranches] = useState([]);
  const [startDate, setStartDate] = useState(() => {
    // Set to today's date by default
    const today = new Date();
    return today.toISOString().split('T')[0];
  });
  const [endDate, setEndDate] = useState(() => {
    // Set to today's date by default
    const today = new Date();
    return today.toISOString().split('T')[0];
  });

  useEffect(() => {
    let mounted = true;
    const load = async () => {
      try {
        const [m, p, b] = await Promise.all([
          fetchMandates(authToken), 
          fetchPayments(authToken),
          fetchBranches(authToken)
        ]);
        if (!mounted) return;
        setMandates(m || []);
        setPayments(p || []);
        setBranches(b || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load dashboard data', err);
      }
    };
    load();
    // Background auto-refresh every 15 seconds (paused while typing)
    const interval = setInterval(() => { if (!isUserBusy()) load(); }, 15000);
    return () => {
      mounted = false;
      clearInterval(interval);
    };
  }, [authToken]);

  // Helper function to check if date falls within range
  const isDateInRange = (dateStr) => {
    if (!dateStr) return false;
    const date = new Date(dateStr);
    const start = new Date(startDate);
    const end = new Date(endDate);
    
    // Reset time to midnight for comparison
    date.setHours(0, 0, 0, 0);
    start.setHours(0, 0, 0, 0);
    end.setHours(23, 59, 59, 999);
    
    return date >= start && date <= end;
  };

  const userBranchName = user?.branchName || user?.branch_name || user?.branch;
  const userHasAllBranches = user?.has_all_branches === true;
  const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];

  const visibleMandates = useMemo(() => {
    if (!mandates) return [];
    
    let filtered = mandates;
    
    // Apply branch filtering
    if (!userHasAllBranches && userBranchIds.length === 0 && userBranchName) {
      filtered = filtered.filter((m) => {
        const branch = m.branchName || m.branch_name || m.branch;
        return branch === userBranchName;
      });
    }
    
    // Apply date range filtering - mandates use created_at field
    filtered = filtered.filter((m) => {
      const date = m.created_at || m.createdAt || m.start_date || m.date;
      return isDateInRange(date);
    });
    
    return filtered;
  }, [mandates, userBranchName, userHasAllBranches, userBranchIds, startDate, endDate]);

  const visiblePayments = useMemo(() => {
    if (!payments) return [];
    
    let filtered = payments;
    
    // Apply branch filtering
    if (!userHasAllBranches && userBranchIds.length === 0 && userBranchName) {
      filtered = filtered.filter((p) => {
        const branch = p.branchName || p.branch_name || p.branch;
        return branch === userBranchName;
      });
    }
    
    // Apply date range filtering - payments use payment_date field
    filtered = filtered.filter((p) => {
      const date = p.payment_date || p.date || p.created_at || p.createdAt;
      return isDateInRange(date);
    });
    
    return filtered;
  }, [payments, userBranchName, userHasAllBranches, userBranchIds, startDate, endDate]);

  const mandateStats = useMemo(
    () => ({
      active: visibleMandates.filter((m) => m.status === 'Active').length,
      waiting: visibleMandates.filter((m) => m.status === 'Waiting Approval').length,
      rejected: visibleMandates.filter((m) => m.status === 'Rejected').length,
      cancelled: visibleMandates.filter((m) => m.status === 'Cancelled').length,
      fullyPaid: visibleMandates.filter((m) => m.status === 'Fully Paid').length,
    }),
    [visibleMandates]
  );

  const paymentStats = useMemo(
    () => ({
      successful: visiblePayments.filter((p) => p.status === 'Successful').length,
      insufficient: visiblePayments.filter((p) => p.status === 'Insufficient Amount').length,
      failed: visiblePayments.filter((p) => p.status === 'Failed').length,
    }),
    [visiblePayments]
  );

  const totalCollected = useMemo(
    () =>
      visiblePayments
        .filter((p) => p.status === 'Successful')
        .reduce((sum, p) => sum + Number(p.amount || 0), 0),
    [visiblePayments]
  );

  // Filter branches based on user access
  const accessibleBranches = useMemo(() => {
    if (!branches || branches.length === 0) return [];
    
    const userHasAllBranches = user?.has_all_branches === true;
    const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];
    const userBranchName = user?.branchName || user?.branch_name || user?.branch;
    
    if (userHasAllBranches) {
      return branches;
    }
    
    if (userBranchIds.length > 0) {
      return branches.filter(b => userBranchIds.includes(b.id));
    }
    
    if (userBranchName) {
      return branches.filter(b => (b.branch_name || b.branchName) === userBranchName);
    }
    
    return branches;
  }, [branches, user]);

  // Calculate collections and mandates grouped by branch - include all accessible branches
  const collectionsByBranch = useMemo(() => {
    const branchMap = {};
    
    // Initialize all accessible branches with 0
    accessibleBranches.forEach(b => {
      const branchName = b.branch_name || b.branchName || 'Unknown';
      branchMap[branchName] = 0;
    });
    
    // Add actual collection amounts
    visiblePayments
      .filter((p) => p.status === 'Successful')
      .forEach((p) => {
        const branch = p.branchName || p.branch_name || p.branch || 'Unknown';
        if (branchMap.hasOwnProperty(branch)) {
          branchMap[branch] += Number(p.amount || 0);
        }
      });
    
    return Object.entries(branchMap)
      .map(([branch, amount]) => ({ branch, amount }))
      .sort((a, b) => b.amount - a.amount);
  }, [visiblePayments, accessibleBranches]);

  const mandatesByBranch = useMemo(() => {
    const branchMap = {};
    
    // Initialize all accessible branches with 0
    accessibleBranches.forEach(b => {
      const branchName = b.branch_name || b.branchName || 'Unknown';
      branchMap[branchName] = 0;
    });
    
    // Add actual mandate counts
    visibleMandates.forEach((m) => {
      const branch = m.branchName || m.branch_name || m.branch || 'Unknown';
      if (branchMap.hasOwnProperty(branch)) {
        branchMap[branch] += 1;
      }
    });
    
    return Object.entries(branchMap)
      .map(([branch, count]) => ({ branch, count }))
      .sort((a, b) => b.count - a.count);
  }, [visibleMandates, accessibleBranches]);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Dashboard</h1>
        <p className="text-gray-600 dark:text-gray-400 mt-1">Overview of mandates and collections</p>
      </div>

      {/* Date Range Selector */}
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-4">
        <div className="flex items-center gap-4 flex-wrap">
          <div className="flex items-center gap-2">
            <Calendar className="w-5 h-5 text-indigo-600 dark:text-indigo-400" />
            <span className="text-sm font-medium text-gray-700 dark:text-gray-300">Date Range:</span>
          </div>
          <div className="flex items-center gap-2">
            <label htmlFor="dashboard_start_date" className="sr-only">Start date</label>
            <input
              id="dashboard_start_date"
              name="start_date"
              type="date"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white text-sm"
            />
            <span className="text-gray-500">to</span>
            <label htmlFor="dashboard_end_date" className="sr-only">End date</label>
            <input
              id="dashboard_end_date"
              name="end_date"
              type="date"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-700 text-gray-900 dark:text-white text-sm"
            />
          </div>
          <button
            type="button"
            onClick={() => {
              const today = new Date().toISOString().split('T')[0];
              setStartDate(today);
              setEndDate(today);
            }}
            className="px-4 py-2 text-sm font-medium text-indigo-600 dark:text-indigo-400 hover:bg-indigo-50 dark:hover:bg-indigo-900/20 rounded-lg transition"
          >
            Today
          </button>
          <button
            type="button"
            onClick={() => {
              const today = new Date();
              const startOfMonth = new Date(today.getFullYear(), today.getMonth(), 1);
              // Format dates without timezone conversion
              const start = startOfMonth.toLocaleDateString('en-CA');
              const end = today.toLocaleDateString('en-CA');
              setStartDate(start);
              setEndDate(end);
            }}
            className="px-4 py-2 text-sm font-medium text-indigo-600 dark:text-indigo-400 hover:bg-indigo-50 dark:hover:bg-indigo-900/20 rounded-lg transition"
          >
            This Month
          </button>
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-6">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm text-gray-600 dark:text-gray-400">Total Mandates</p>
              <p className="text-2xl font-bold text-gray-800 dark:text-gray-100 mt-1">{visibleMandates.length}</p>
            </div>
            <FileText className="w-10 h-10 text-indigo-600" />
          </div>
        </div>
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm text-gray-600 dark:text-gray-400">Active Mandates</p>
              <p className="text-2xl font-bold text-green-600 mt-1">{mandateStats.active}</p>
            </div>
            <CheckCircle className="w-10 h-10 text-green-600" />
          </div>
        </div>
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm text-gray-600 dark:text-gray-400">Total Payments</p>
        <p className="text-2xl font-bold text-gray-800 dark:text-gray-100 mt-1">{visiblePayments.length}</p>
            </div>
            <DollarSign className="w-10 h-10 text-blue-600" />
          </div>
        </div>
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm text-gray-600 dark:text-gray-400">Total Collected</p>
              <p className="text-2xl font-bold text-gray-800 dark:text-gray-100 mt-1">
                TZS {totalCollected.toLocaleString()}
              </p>
            </div>
            <TrendingUp className="w-10 h-10 text-green-600" />
          </div>
        </div>
      </div>

      {/* Branch Summary Section */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <h2 className="text-xl font-bold text-gray-800 dark:text-gray-100 mb-4 flex items-center gap-2">
            <FileText className="w-5 h-5 text-indigo-600" />
            Mandates by Branch
          </h2>
          <div className="space-y-3 max-h-96 overflow-y-auto pr-2">
            {mandatesByBranch.length > 0 ? (
              mandatesByBranch.map((item, idx) => (
                <div key={item.branch} className="flex items-center justify-between p-3 bg-gray-50 dark:bg-gray-700 rounded">
                  <div className="flex items-center gap-2">
                    <div className="w-6 h-6 rounded-full bg-indigo-500 flex items-center justify-center text-white text-xs font-bold">
                      {idx + 1}
                    </div>
                    <span className="text-gray-800 dark:text-gray-200 font-medium truncate">{item.branch}</span>
                  </div>
                  <span className="text-gray-800 dark:text-gray-100 font-semibold">{item.count}</span>
                </div>
              ))
            ) : (
              <p className="text-gray-600 dark:text-gray-300 text-sm text-center py-4">No mandate data</p>
            )}
          </div>
        </div>

        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <h2 className="text-xl font-bold text-gray-800 dark:text-gray-100 mb-4 flex items-center gap-2">
            <DollarSign className="w-5 h-5 text-blue-600" />
            Collections by Branch
          </h2>
          <div className="space-y-3 max-h-96 overflow-y-auto pr-2">
            {collectionsByBranch.length > 0 ? (
              collectionsByBranch.map((item, idx) => (
                <div key={item.branch} className="flex items-center justify-between p-3 bg-gray-50 dark:bg-gray-700 rounded">
                  <div className="flex items-center gap-2">
                    <div className="w-6 h-6 rounded-full bg-blue-500 flex items-center justify-center text-white text-xs font-bold">
                      {idx + 1}
                    </div>
                    <span className="text-gray-800 dark:text-gray-200 font-medium truncate">{item.branch}</span>
                  </div>
                  <span className="text-gray-800 dark:text-gray-100 font-semibold whitespace-nowrap ml-2">
                    TZS {item.amount.toLocaleString()}
                  </span>
                </div>
              ))
            ) : (
              <p className="text-gray-600 dark:text-gray-300 text-sm text-center py-4">No collections data</p>
            )}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <h2 className="text-xl font-bold text-gray-800 dark:text-gray-100 mb-4 flex items-center gap-2">
            <PieChart className="w-5 h-5" />
            Mandate Status Distribution
          </h2>
          <div className="space-y-4">
            {[
              { label: 'Active', count: mandateStats.active, color: 'bg-green-500' },
              { label: 'Waiting Approval', count: mandateStats.waiting, color: 'bg-yellow-500' },
              { label: 'Rejected', count: mandateStats.rejected, color: 'bg-red-500' },
              { label: 'Cancelled', count: mandateStats.cancelled, color: 'bg-gray-500' },
              { label: 'Fully Paid', count: mandateStats.fullyPaid, color: 'bg-emerald-500' },
            ].map((item) => (
              <div key={item.label} className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <div className={`w-4 h-4 ${item.color} rounded`} />
                  <span className="text-gray-700 dark:text-gray-300">{item.label}</span>
                </div>
                <span className="font-semibold text-gray-800 dark:text-gray-100">{item.count}</span>
              </div>
            ))}
          </div>
        </div>

        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <h2 className="text-xl font-bold text-gray-800 dark:text-gray-100 mb-4 flex items-center gap-2">
            <TrendingUp className="w-5 h-5" />
            Payment Status Distribution
          </h2>
          <div className="space-y-4">
            {[
              { label: 'Successful', count: paymentStats.successful, icon: CheckCircle, color: 'text-green-500' },
              { label: 'Insufficient Amount', count: paymentStats.insufficient, icon: Clock, color: 'text-yellow-500' },
              { label: 'Failed', count: paymentStats.failed, icon: XCircle, color: 'text-red-500' },
            ].map((item) => {
              const Icon = item.icon;
              return (
                <div key={item.label} className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Icon className={`w-4 h-4 ${item.color}`} />
                    <span className="text-gray-700 dark:text-gray-300">{item.label}</span>
                  </div>
                  <span className="font-semibold text-gray-800 dark:text-gray-100">{item.count}</span>
                </div>
              );
            })}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <h2 className="text-xl font-bold text-gray-800 dark:text-gray-100 mb-4">Recent Mandates</h2>
          <div className="space-y-3">
            {visibleMandates.slice(0, 5).map((mandate) => (
              <div
                key={mandate.id}
                className="flex items-center justify-between p-3 bg-gray-50 dark:bg-gray-700 rounded"
              >
                <div>
                  <p className="font-medium text-gray-800 dark:text-gray-100">
                    {mandate.customer_name || mandate.customerName || 'Customer'}
                  </p>
                  <p className="text-sm text-gray-600 dark:text-gray-400">
                    {mandate.check_number || mandate.checkNumber || ''}
                  </p>
                  <p className="text-xs text-gray-500 dark:text-gray-400">
                    {mandate.branch_name || mandate.branchName || mandate.branch || ''}
                  </p>
                </div>
                <span
                  className={`px-3 py-1 rounded text-xs font-semibold ${
                    mandate.status === 'Active'
                      ? 'bg-green-100 text-green-700'
                      : mandate.status === 'Waiting Approval'
                      ? 'bg-yellow-100 text-yellow-700'
                      : mandate.status === 'Rejected'
                      ? 'bg-red-100 text-red-700'
                      : 'bg-gray-100 text-gray-700'
                  }`}
                >
                  {mandate.status}
                </span>
              </div>
            ))}
          </div>
        </div>

        <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
          <h2 className="text-xl font-bold text-gray-800 dark:text-gray-100 mb-4">Recent Payments</h2>
          <div className="space-y-3">
            {visiblePayments.slice(0, 5).map((payment) => {
              const customerName = payment.customer_name || payment.customerName || 'Customer';
              const checkNumber = payment.check_number || payment.checkNumber || '';
              const branchName = payment.branch_name || payment.branchName || payment.branch || '';
              const paymentDate = payment.payment_date || payment.date || payment.created_at || '';
              const amount = Number(payment.amount || 0);

              return (
                <div
                  key={payment.id}
                  className="flex items-center justify-between p-3 bg-gray-50 dark:bg-gray-700 rounded"
                >
                  <div>
                    <p className="font-medium text-gray-800 dark:text-gray-100">{customerName}</p>
                    <p className="text-sm text-gray-600 dark:text-gray-400">
                      {checkNumber || 'N/A'}{branchName ? ` • ${branchName}` : ''}
                    </p>
                    <p className="text-xs text-gray-500 dark:text-gray-400">{paymentDate}</p>
                  </div>
                  <div className="text-right">
                    <p className="font-semibold text-gray-800 dark:text-gray-100 whitespace-nowrap">
                      TZS {amount.toLocaleString()}
                    </p>
                    <span
                      className={`inline-block mt-1 px-3 py-1 rounded text-xs font-semibold ${
                        payment.status === 'Successful'
                          ? 'bg-green-100 text-green-700'
                          : payment.status === 'Insufficient Amount'
                          ? 'bg-yellow-100 text-yellow-700'
                          : payment.status === 'Failed'
                          ? 'bg-red-100 text-red-700'
                          : 'bg-orange-100 text-orange-700'
                      }`}
                    >
                      {payment.status}
                    </span>
                  </div>
                </div>
              );
            })}

            {visiblePayments.length === 0 && (
              <p className="text-sm text-gray-500 dark:text-gray-400">No recent payments found.</p>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
