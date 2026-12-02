import React, { useMemo, useState, useEffect } from 'react';
import { FileText, Search, AlertTriangle } from 'lucide-react';
import Swal from 'sweetalert2';
import { fetchMandates, fetchBranches, liquidateMandate, formatApiErrorMessage } from '../api';
import { useApp } from '../context/AppContext';

export function LiquidateMandate() {
  const { user, authToken } = useApp();
  const [search, setSearch] = useState('');
  const [selectedId, setSelectedId] = useState(null);
  const [step, setStep] = useState('select'); // 'select' | 'confirm'
  const [loading, setLoading] = useState(false);
  const [mandates, setMandates] = useState([]);
  const [branches, setBranches] = useState([]);

  useEffect(() => {
    let mounted = true;
    const load = async () => {
      try {
        const data = await fetchMandates(authToken);
        if (!mounted) return;
        setMandates(data || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load mandates for liquidation', err);
      }
    };
    load();
    return () => {
      mounted = false;
    };
  }, [authToken]);

  useEffect(() => {
    let mounted = true;
    const loadBranches = async () => {
      try {
        const data = await fetchBranches(authToken);
        if (!mounted) return;
        setBranches(data || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load branches for liquidation filter', err);
      }
    };
    loadBranches();
    return () => {
      mounted = false;
    };
  }, [authToken]);
  const userBranchName = user?.branchName || user?.branch_name || user?.branch;
  const userHasAllBranches = user?.has_all_branches === true;
  const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];

  const allowedBranchNames = useMemo(() => {
    if (userHasAllBranches) return null;
    if (userBranchIds.length > 0) {
      const idToName = new Map();
      (branches || []).forEach((b) => {
        const name = b.branch_name || b.branchName || b.branch;
        if (name) idToName.set(String(b.id), name.toString());
      });
      const names = userBranchIds.map((id) => idToName.get(String(id))).filter(Boolean);
      return new Set(names);
    }
    if (userBranchName) return new Set([userBranchName.toString()]);
    return new Set();
  }, [branches, userHasAllBranches, userBranchIds, userBranchName]);

  const filteredMandates = useMemo(() => {
    const term = search.toLowerCase();

    const base = (mandates || []).filter((m) => {
      const mandateBranchName = m.branchName || m.branch_name || m.branch;
      
      // Branch access check
      if (userHasAllBranches) {
        return true; // Can see all branches
      } else if (userBranchIds.length > 0) {
        return allowedBranchNames instanceof Set && allowedBranchNames.has((mandateBranchName || '').toString());
      } else if (userBranchName) {
        // Staff/Branch Manager: only their branch
        return mandateBranchName === userBranchName;
      }
      return false;
    });

    return base
      // only active or waiting approval mandates can be liquidated
      .filter((m) => m.status === 'Active' || m.status === 'Waiting Approval')
      .map((m) => {
        const customerName =
          m.customer_name ||
          m.customerName ||
          [m.customerFirstName, m.customerMiddleName, m.customerLastName]
            .filter(Boolean)
            .join(' ');

        if (!customerName) return null;

        return {
          id: m.id,
          customerId: m.customer_id || m.customerId,
          customerName,
          mandateId: m.mandate_id || m.mandateId || `MAND-${String(m.id).padStart(4, '0')}`,
          checkNumber: m.check_number || m.checkNumber || 'N/A',
          amount: m.totalAmount || m.total_amount || m.amount,
          frequency: m.frequency,
          frequencyType: (m.frequencyType || m.frequency_type || '').toUpperCase(),
          startDate: m.start_date || m.startDate,
          endDate: m.end_date || m.endDate,
          status: m.status,
          phoneNumber: m.phone_number || m.phoneNumber || '',
          accountNumber: m.debit_account || m.debitAccount || m.account_number || m.accountNumber || '',
          requestId: m.request_id || m.requestId || '',
        };
      })
      .filter(Boolean)
      .filter((m) => {
        if (!term) return true;
        const name = m.customerName?.toLowerCase() || '';
        const id = m.mandateId?.toLowerCase() || '';
        const check = m.checkNumber?.toLowerCase() || '';
        return name.includes(term) || id.includes(term) || check.includes(term);
      });
  }, [search, mandates, userBranchName, userHasAllBranches, userBranchIds, allowedBranchNames]);

  const selectedMandate = filteredMandates.find((m) => m.id === selectedId) || null;

  const today = new Date();
  const tomorrow = new Date();
  tomorrow.setDate(today.getDate() + 1);

  // Format as dd-MM-yyyy for CRDB
  const formatCrdbDate = (d) => {
    const day = String(d.getDate()).padStart(2, '0');
    const month = String(d.getMonth() + 1).padStart(2, '0');
    const year = d.getFullYear();
    return `${day}-${month}-${year}`;
  };

  const formatDate = (d) => d.toISOString().slice(0, 10);

  const handleProceed = () => {
    if (!selectedMandate) {
      Swal.fire({
        icon: 'warning',
        title: 'No mandate selected',
        text: 'Please select a mandate to liquidate.',
      });
      return;
    }
    setStep('confirm');
  };

  const handleConfirmLiquidation = async () => {
    if (!selectedMandate) return;

    const confirmation = await Swal.fire({
      icon: 'warning',
      title: 'Confirm liquidation request',
      html: `<p class="text-sm">You are about to send a <strong>liquidation request</strong> for mandate <strong>${selectedMandate.mandateId}</strong>.<br/>This will effectively set the mandate amount to <strong>0</strong> and close it.</p>`,
      showCancelButton: true,
      confirmButtonText: 'Yes, submit liquidation',
      cancelButtonText: 'Cancel',
      confirmButtonColor: '#dc2626',
    });

    if (!confirmation.isConfirmed) return;

    setLoading(true);
    try {
      await liquidateMandate({
        mandate_id: selectedMandate.id,
        phone_number: selectedMandate.phoneNumber || selectedMandate.phone_number,
        debit_account: selectedMandate.accountNumber || selectedMandate.account_number,
        request_id: selectedMandate.requestId || selectedMandate.mandateId,
        reason: 'Mandate liquidation',
        requested_by: user?.email || 'system',
      }, authToken);

      Swal.fire({
        icon: 'success',
        title: 'Mandate successfully cancelled',
        text: '',
      });
      setSelectedId(null);
      setStep('select');

      // refresh list
      try {
        const data = await fetchMandates(authToken);
        setMandates(data || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to refresh mandates after liquidation', err);
      }
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Failed to liquidate mandate', err);

      const text = formatApiErrorMessage(err, 'Failed to submit liquidation request. Please try again.');
      const action = await Swal.fire({
        icon: 'error',
        title: 'Liquidation failed',
        text,
        showCancelButton: true,
        confirmButtonText: 'Retry',
        cancelButtonText: 'Close',
      });

      if (action.isConfirmed) {
        setTimeout(() => handleConfirmLiquidation(), 0);
      }
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100 flex items-center gap-2">
          <FileText className="w-7 h-7 text-indigo-600" />
          Liquidate Mandate
        </h1>
      </div>

      <p className="text-sm text-gray-600 dark:text-gray-400 max-w-3xl">
        Liquidation here means sending a <span className="font-semibold">new request</span> for an existing mandate with
        zero amount, effectively terminating it. The system will automatically set the amount to 0, frequency to DAILY
        with frequency 1, start date to <span className="font-semibold">today</span> and end date to <span className="font-semibold">tomorrow</span> (dates sent as dd-MM-yyyy).
      </p>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6 items-start">
        {/* Left: search + list */}
        <div className="lg:col-span-1 space-y-3">
          <div className="relative">
            <span className="absolute inset-y-0 left-0 pl-3 flex items-center text-gray-400">
              <Search className="w-4 h-4" />
            </span>
            <input
              id="liquidate_search"
              name="liquidate_search"
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              autoComplete="off"
              spellCheck="false"
              onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
              className="w-full pl-9 pr-3 py-2 border rounded-lg dark:bg-gray-800 dark:border-gray-700"
              placeholder="Search by customer, mandate ID or check number"
            />
          </div>

          <div className="border rounded-lg dark:border-gray-700 max-h-[420px] overflow-y-auto bg-white dark:bg-gray-900 divide-y dark:divide-gray-800">
            {filteredMandates.length === 0 && (
              <div className="p-4 text-sm text-gray-500 dark:text-gray-400">No mandates found.</div>
            )}
            {filteredMandates.map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => {
                  setSelectedId(m.id);
                  setStep('select');
                }}
                className={`w-full text-left p-3 text-sm hover:bg-indigo-50 dark:hover:bg-gray-800 transition flex flex-col gap-1 ${
                  selectedId === m.id ? 'bg-indigo-50 dark:bg-gray-800 border-l-4 border-indigo-500' : ''
                }`}
              >
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-gray-900 dark:text-gray-100">{m.customerName}</span>
                  <span className="text-xs px-2 py-0.5 rounded-full bg-amber-100 text-amber-800">
                    {m.status}
                  </span>
                </div>
                <div className="text-xs text-gray-600 dark:text-gray-400 flex flex-wrap gap-2">
                  <span>Mandate ID: {m.mandateId}</span>
                  <span>Check: {m.checkNumber}</span>
                </div>
                <div className="text-xs text-gray-700 dark:text-gray-300 flex justify-between">
                  <span>Amount: {m.amount}</span>
                  <span>Freq: {m.frequency} {m.frequencyType}</span>
                </div>
              </button>
            ))}
          </div>
        </div>

        {/* Right: stepper */}
        <div className="lg:col-span-2 space-y-4">
          {!selectedMandate ? (
            <div className="flex flex-col items-center justify-center border-2 border-dashed rounded-lg p-10 text-center dark:border-gray-700">
              <AlertTriangle className="w-10 h-10 text-amber-500 mb-3" />
              <p className="text-sm font-medium text-gray-700 dark:text-gray-200">No mandate selected</p>
              <p className="text-xs text-gray-500 dark:text-gray-400 mt-1">
                Search and select an active mandate from the left panel to start the liquidation request.
              </p>
            </div>
          ) : (
            <div className="space-y-4">
              {/* Step indicator */}
              <div className="flex items-center gap-3 text-xs text-gray-600 dark:text-gray-400">
                <div className={`flex items-center gap-2 ${step === 'select' ? 'font-semibold text-indigo-600' : ''}`}>
                  <span className="w-5 h-5 rounded-full border flex items-center justify-center text-[11px]">
                    1
                  </span>
                  Select mandate
                </div>
                <span className="h-px flex-1 bg-gray-300 dark:bg-gray-700" />
                <div className={`flex items-center gap-2 ${step === 'confirm' ? 'font-semibold text-indigo-600' : ''}`}>
                  <span className="w-5 h-5 rounded-full border flex items-center justify-center text-[11px]">
                    2
                  </span>
                  Confirm liquidation request
                </div>
              </div>

              {step === 'select' && (
                <div className="bg-white dark:bg-gray-900 rounded-lg shadow p-4 space-y-3">
                  <h2 className="font-semibold text-gray-900 dark:text-gray-100">Mandate details</h2>
                  <p className="text-xs text-gray-600 dark:text-gray-400">
                    Review the existing mandate details. If this is the correct mandate, proceed to generate a
                    liquidation request.
                  </p>
                  <div className="grid grid-cols-2 md:grid-cols-3 gap-2 text-xs text-gray-700 dark:text-gray-300">
                    <div>
                      <div className="text-gray-500 text-[11px]">Customer</div>
                      <div>{selectedMandate.customerName}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Mandate ID</div>
                      <div>{selectedMandate.mandateId}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Check number</div>
                      <div>{selectedMandate.checkNumber}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Amount</div>
                      <div>{selectedMandate.amount}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Frequency</div>
                      <div>
                        {selectedMandate.frequency} {selectedMandate.frequencyType}
                      </div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Start date</div>
                      <div>{selectedMandate.startDate}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">End date</div>
                      <div>{selectedMandate.endDate}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Status</div>
                      <div>{selectedMandate.status}</div>
                    </div>
                  </div>

                  <div className="flex justify-end">
                    <button
                      type="button"
                      onClick={handleProceed}
                      className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold"
                    >
                      Continue to liquidation
                    </button>
                  </div>
                </div>
              )}

              {step === 'confirm' && (
                <div className="bg-white dark:bg-gray-900 rounded-lg shadow p-4 space-y-4">
                  <div className="flex items-center gap-2">
                    <AlertTriangle className="w-4 h-4 text-red-500" />
                    <h2 className="font-semibold text-gray-900 dark:text-gray-100">Liquidation request summary</h2>
                  </div>
                  <p className="text-xs text-gray-600 dark:text-gray-400">
                    This is the new request that will be sent to liquidate the mandate. Amounts will be set to zero and
                    the mandate will effectively be closed once processed.
                  </p>

                  <div className="grid grid-cols-2 md:grid-cols-3 gap-2 text-xs text-gray-700 dark:text-gray-300">
                    <div>
                      <div className="text-gray-500 text-[11px]">Customer</div>
                      <div>{selectedMandate.customerName}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Original Mandate ID</div>
                      <div>{selectedMandate.mandateId}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Check number</div>
                      <div>{selectedMandate.checkNumber}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Total Amount</div>
                      <div>0.00</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Installment Amount</div>
                      <div>0.00</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Frequency</div>
                      <div>1 DAILY</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">Start date</div>
                      <div>{formatCrdbDate(today)}</div>
                    </div>
                    <div>
                      <div className="text-gray-500 text-[11px]">End date</div>
                      <div>{formatCrdbDate(tomorrow)}</div>
                    </div>
                  </div>

                  <div className="flex justify-between">
                    <button
                      type="button"
                      onClick={() => setStep('select')}
                      className="px-4 py-2 rounded-lg border text-sm font-semibold"
                    >
                      Back
                    </button>
                    <button
                      type="button"
                      onClick={handleConfirmLiquidation}
                      disabled={loading}
                      className="px-4 py-2 rounded-lg bg-red-600 text-white text-sm font-semibold disabled:opacity-60 disabled:cursor-not-allowed"
                    >
                      {loading ? 'Submitting...' : 'Confirm liquidation'}
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
