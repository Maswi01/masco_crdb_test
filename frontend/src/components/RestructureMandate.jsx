import React, { useEffect, useMemo, useState } from 'react';
import { Search, RefreshCw } from 'lucide-react';
import Swal from 'sweetalert2';
import { fetchMandates, restructureMandate, formatApiErrorMessage } from '../api';
import { useApp } from '../context/AppContext';

const toDateInput = (v) => (v ? String(v).slice(0, 10) : '');
const toCrdbDate = (iso) => {
  const [yyyy, mm, dd] = (iso || '').split('-');
  return yyyy && mm && dd ? `${dd}-${mm}-${yyyy}` : iso;
};

export function RestructureMandate() {
  const { authToken } = useApp();
  const [mandates, setMandates] = useState([]);
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState(null);
  const [form, setForm] = useState(null);
  const [submitting, setSubmitting] = useState(false);

  const load = async () => {
    try {
      const data = await fetchMandates(authToken);
      setMandates(data || []);
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Failed to load mandates for restructure', err);
    }
  };

  useEffect(() => {
    load();
  }, [authToken]);

  const activeMandates = useMemo(() => {
    const term = search.toLowerCase();
    return (mandates || [])
      .filter((m) => m.status === 'Active')
      .filter((m) => {
        if (!term) return true;
        return [m.customer_name, m.check_number, m.request_id]
          .some((v) => (v || '').toString().toLowerCase().includes(term));
      });
  }, [mandates, search]);

  const select = (m) => {
    setSelected(m);
    setForm({
      totalAmount: String(m.total_amount ?? ''),
      installmentAmount: String(m.installment_amount ?? ''),
      startDate: toDateInput(m.start_date),
      endDate: toDateInput(m.end_date),
      frequency: String(m.frequency ?? '1'),
      frequencyType: (m.frequency_type || 'monthly').toLowerCase(),
      billDetails: 'Loan repayment via CRDB Direct Debit',
      phoneNumber: m.phone_number || '',
      debitAccount: m.account_number || '',
    });
  };

  const change = (e) => setForm({ ...form, [e.target.name]: e.target.value });

  const submit = async () => {
    const { totalAmount, installmentAmount, startDate, endDate, frequency, frequencyType, phoneNumber, debitAccount } = form;
    if (!totalAmount || !installmentAmount || !startDate || !endDate || !frequency || !frequencyType || !phoneNumber || !debitAccount) {
      Swal.fire({ icon: 'warning', title: 'Missing fields', text: 'Please fill in all required fields.' });
      return;
    }
    const confirmation = await Swal.fire({
      icon: 'warning',
      title: 'Confirm restructure',
      html: `<p class="text-sm">The active mandate for <strong>${selected.customer_name || ''}</strong> will be restructured with the new amounts and dates. The current mandate record will be marked Completed and kept as history.</p>`,
      showCancelButton: true,
      confirmButtonText: 'Yes, restructure',
    });
    if (!confirmation.isConfirmed) return;

    setSubmitting(true);
    try {
      await restructureMandate({
        mandateId: selected.id,
        phoneNumber,
        debitAccount,
        totalAmount: Number(totalAmount),
        installmentAmount: Number(installmentAmount),
        startDate: toCrdbDate(startDate),
        endDate: toCrdbDate(endDate),
        frequency: Number(frequency),
        frequencyType: frequencyType.toUpperCase(),
        billDetails: form.billDetails,
      }, authToken);
      await Swal.fire({ icon: 'success', title: 'Mandate restructured', text: 'The mandate has been restructured.' });
      setSelected(null);
      setForm(null);
      load();
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Failed to restructure mandate', err);
      Swal.fire({ icon: 'error', title: 'Restructure failed', text: formatApiErrorMessage(err, 'Failed to restructure mandate. Please try again.') });
    } finally {
      setSubmitting(false);
    }
  };

  const inputClass = 'w-full px-3 py-2 border rounded-lg dark:bg-gray-800 dark:border-gray-700';
  const labelClass = 'block text-xs font-medium text-gray-600 dark:text-gray-300 mb-1';

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Restructure Mandate</h1>
        <button type="button" onClick={load} className="inline-flex items-center gap-2 px-3 py-2 text-sm border rounded-lg">
          <RefreshCw className="w-4 h-4" /> Refresh
        </button>
      </div>
      <p className="text-sm text-gray-600 dark:text-gray-400 max-w-3xl">
        Restructure an active mandate with new amounts and dates without liquidating it. The previous mandate record
        is marked Completed and kept as history.
      </p>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6 items-start">
        <div className="lg:col-span-1 space-y-3">
          <div className="relative">
            <span className="absolute inset-y-0 left-0 pl-3 flex items-center text-gray-400"><Search className="w-4 h-4" /></span>
            <input
              id="restructure_search"
              name="restructure_search"
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              autoComplete="off"
              className="w-full pl-9 pr-3 py-2 border rounded-lg dark:bg-gray-800 dark:border-gray-700"
              placeholder="Search by customer, check number or branch"
            />
          </div>
          <div className="border rounded-lg dark:border-gray-700 max-h-105 overflow-y-auto bg-white dark:bg-gray-900 divide-y dark:divide-gray-800">
            {activeMandates.length === 0 && <div className="p-4 text-sm text-gray-500">No active mandates found.</div>}
            {activeMandates.map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => select(m)}
                className={`w-full text-left p-3 text-sm hover:bg-indigo-50 dark:hover:bg-gray-800 ${selected?.id === m.id ? 'bg-indigo-50 dark:bg-gray-800 border-l-4 border-indigo-500' : ''}`}
              >
                <div className="font-semibold text-gray-900 dark:text-gray-100">{m.customer_name}</div>
                <div className="text-xs text-gray-600 dark:text-gray-400">Check: {m.check_number || 'N/A'}</div>
                <div className="text-xs text-gray-700 dark:text-gray-300">
                  {m.total_amount} / {m.installment_amount} every {m.frequency} {(m.frequency_type || '').toUpperCase()}
                </div>
              </button>
            ))}
          </div>
        </div>

        <div className="lg:col-span-2">
          {!selected || !form ? (
            <div className="border-2 border-dashed rounded-lg p-10 text-center text-sm text-gray-500 dark:border-gray-700">
              Select an active mandate to restructure.
            </div>
          ) : (
            <div className="bg-white dark:bg-gray-900 rounded-lg shadow p-4 space-y-4">
              <div className="text-xs text-gray-600 dark:text-gray-400">
                Current: total {selected.total_amount}, installment {selected.installment_amount},{' '}
                {toDateInput(selected.start_date)} to {toDateInput(selected.end_date)}
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <div>
                  <label className={labelClass} htmlFor="restructure_total">New total amount</label>
                  <input id="restructure_total" name="totalAmount" type="number" min="0" step="0.01" value={form.totalAmount} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_installment">New installment amount</label>
                  <input id="restructure_installment" name="installmentAmount" type="number" min="0" step="0.01" value={form.installmentAmount} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_start">Start date</label>
                  <input id="restructure_start" name="startDate" type="date" value={form.startDate} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_end">End date</label>
                  <input id="restructure_end" name="endDate" type="date" value={form.endDate} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_frequency">Frequency</label>
                  <input id="restructure_frequency" name="frequency" type="number" min="1" value={form.frequency} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_frequency_type">Frequency type</label>
                  <select id="restructure_frequency_type" name="frequencyType" value={form.frequencyType} onChange={change} className={inputClass}>
                    <option value="daily">Daily</option>
                    <option value="weekly">Weekly</option>
                    <option value="monthly">Monthly</option>
                  </select>
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_account">Debit account</label>
                  <input id="restructure_account" name="debitAccount" type="text" value={form.debitAccount} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_phone">Phone number</label>
                  <input id="restructure_phone" name="phoneNumber" type="text" value={form.phoneNumber} onChange={change} className={inputClass} />
                </div>
                <div className="md:col-span-2">
                  <label className={labelClass} htmlFor="restructure_bill">Bill details</label>
                  <input id="restructure_bill" name="billDetails" type="text" maxLength={255} value={form.billDetails} onChange={change} className={inputClass} />
                </div>
              </div>
              <div className="flex justify-end">
                <button
                  type="button"
                  onClick={submit}
                  disabled={submitting}
                  className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold disabled:opacity-60"
                >
                  {submitting ? 'Submitting...' : 'Submit restructure'}
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
