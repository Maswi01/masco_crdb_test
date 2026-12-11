import React, { useEffect, useMemo, useState } from 'react';
import { Search, RefreshCw, User, CalendarDays, Wallet, Repeat, ArrowRight } from 'lucide-react';
import Swal from 'sweetalert2';
import { fetchMandates, restructureMandate, formatApiErrorMessage } from '../api';
import { useApp } from '../context/AppContext';

const toDateInput = (v) => (v ? String(v).slice(0, 10) : '');
const toCrdbDate = (iso) => {
  const [yyyy, mm, dd] = (iso || '').split('-');
  return yyyy && mm && dd ? `${dd}-${mm}-${yyyy}` : iso;
};
const formatAmountInput = (v) => String(v).replace(/[^0-9]/g, '').replace(/\B(?=(\d{3})+(?!\d))/g, ',');
const formatMoney = (v) => {
  const n = Number(v);
  return Number.isFinite(n) ? n.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : '-';
};

const emptyForm = (m) => ({
  totalAmount: '',
  installmentAmount: '',
  startDate: '',
  endDate: '',
  frequency: '1',
  frequencyType: 'monthly',
  billDetails: 'Loan repayment via CRDB Direct Debit',
  phoneNumber: m.phone_number || '',
  debitAccount: m.account_number || '',
});

function Detail({ icon: Icon, label, value }) {
  return (
    <div className="flex items-start gap-3 rounded-lg bg-white/70 dark:bg-gray-800/60 p-3">
      <Icon className="w-5 h-5 mt-0.5 text-indigo-600 dark:text-indigo-300 shrink-0" />
      <div className="min-w-0">
        <div className="text-xs uppercase tracking-wide text-gray-500 dark:text-gray-400">{label}</div>
        <div className="text-base font-semibold text-gray-900 dark:text-gray-100 wrap-break-word">{value}</div>
      </div>
    </div>
  );
}

function ReviewRow({ label, current, next }) {
  return (
    <div className="rounded-lg border dark:border-gray-700 p-3">
      <div className="text-xs text-gray-500 dark:text-gray-400 mb-1">{label}</div>
      {current !== undefined && (
        <div className="flex items-center gap-2 text-sm text-gray-500 dark:text-gray-400">
          <span className="line-through">{current}</span>
          <ArrowRight className="w-4 h-4" />
        </div>
      )}
      <div className="font-semibold text-gray-900 dark:text-gray-100 wrap-break-word">{next}</div>
    </div>
  );
}

export function RestructureMandate() {
  const { authToken } = useApp();
  const [mandates, setMandates] = useState([]);
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState(null);
  const [form, setForm] = useState(null);
  const [step, setStep] = useState('form'); // 'form' | 'review'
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
    setForm(emptyForm(m));
    setStep('form');
  };

  const change = (e) => {
    const { name, value } = e.target;
    setForm({ ...form, [name]: name === 'totalAmount' || name === 'installmentAmount' ? formatAmountInput(value) : value });
  };

  const toNumber = (v) => Number(String(v).replace(/,/g, ''));

  const next = () => {
    const { totalAmount, installmentAmount, startDate, endDate, frequency, frequencyType } = form;
    if (!totalAmount || !installmentAmount || !startDate || !endDate || !frequency || !frequencyType) {
      Swal.fire({ icon: 'warning', title: 'Missing fields', text: 'Please fill in all required fields.' });
      return;
    }
    if (endDate < startDate) {
      Swal.fire({ icon: 'warning', title: 'Invalid dates', text: 'End date cannot be before the start date.' });
      return;
    }
    setStep('review');
  };

  const submit = async () => {
    const { totalAmount, installmentAmount, startDate, endDate, frequency, frequencyType, phoneNumber, debitAccount } = form;
    setSubmitting(true);
    try {
      await restructureMandate({
        mandateId: selected.id,
        phoneNumber,
        debitAccount,
        totalAmount: toNumber(totalAmount),
        installmentAmount: toNumber(installmentAmount),
        startDate: toCrdbDate(startDate),
        endDate: toCrdbDate(endDate),
        frequency: Number(frequency),
        frequencyType: frequencyType.toUpperCase(),
        billDetails: form.billDetails,
      }, authToken);
      await Swal.fire({
        icon: 'success',
        title: 'Restructure request submitted',
        text: 'The new mandate is now Waiting Approval and becomes Active once the customer approves. The previous mandate has been cancelled.',
      });
      setSelected(null);
      setForm(null);
      setStep('form');
      load();
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Failed to restructure mandate', err);
      const action = await Swal.fire({
        icon: 'error',
        title: 'Restructure failed',
        text: formatApiErrorMessage(err, 'Failed to restructure mandate. Please try again.'),
        showCancelButton: true,
        confirmButtonText: 'Retry',
        cancelButtonText: 'Back to form',
      });
      if (action.isConfirmed) {
        setTimeout(() => submit(), 0);
      } else {
        setStep('form');
      }
    } finally {
      setSubmitting(false);
    }
  };

  const inputClass = 'w-full px-4 py-2 border rounded-lg dark:bg-gray-700 dark:border-gray-600';
  const readOnlyClass = `${inputClass} bg-gray-100 dark:bg-gray-800 text-gray-600 dark:text-gray-300 cursor-not-allowed`;
  const labelClass = 'block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1';

  const currentTile = selected && (
    <div className="rounded-xl border border-indigo-200 dark:border-indigo-900 bg-linear-to-br from-indigo-50 via-white to-teal-50 dark:from-indigo-950 dark:via-gray-900 dark:to-teal-950 shadow-md p-6 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="w-12 h-12 rounded-full bg-indigo-600 text-white flex items-center justify-center">
            <User className="w-6 h-6" />
          </div>
          <div>
            <div className="text-xs uppercase tracking-wide text-indigo-600 dark:text-indigo-300 font-semibold">Current mandate</div>
            <div className="text-xl font-bold text-gray-900 dark:text-gray-100">{selected.customer_name}</div>
            <div className="text-sm text-gray-600 dark:text-gray-400">Check number: {selected.check_number || 'N/A'}</div>
          </div>
        </div>
        <span className="px-3 py-1 rounded-full text-xs font-semibold bg-green-100 text-green-800">{selected.status}</span>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3">
        <Detail icon={Wallet} label="Total amount" value={formatMoney(selected.total_amount)} />
        <Detail icon={Wallet} label="Installment" value={formatMoney(selected.installment_amount)} />
        <Detail icon={Repeat} label="Frequency" value={`${selected.frequency} ${(selected.frequency_type || '').toUpperCase()}`} />
        <Detail icon={CalendarDays} label="Period" value={`${toDateInput(selected.start_date)} to ${toDateInput(selected.end_date)}`} />
      </div>
    </div>
  );

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Restructure Mandate</h1>
        <button type="button" onClick={load} className="inline-flex items-center gap-2 px-3 py-2 text-sm border rounded-lg">
          <RefreshCw className="w-4 h-4" /> Refresh
        </button>
      </div>
      <p className="text-sm text-gray-600 dark:text-gray-400 max-w-3xl">
        Restructure an active mandate with new amounts and dates without liquidating it. The previous mandate is
        cancelled and kept as history; the new mandate stays Waiting Approval until the customer approves it.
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

        <div className="lg:col-span-2 space-y-4">
          {!selected || !form ? (
            <div className="border-2 border-dashed rounded-lg p-10 text-center text-sm text-gray-500 dark:border-gray-700">
              Select an active mandate to restructure.
            </div>
          ) : step === 'review' ? (
            <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-6 space-y-5">
              <h2 className="text-2xl font-bold text-gray-900 dark:text-gray-100">Review Restructure Request</h2>
              {currentTile}
              <p className="text-sm text-gray-700 dark:text-gray-300">
                Please review all details carefully before submitting. The current mandate will be cancelled and the new
                mandate will wait for customer approval.
              </p>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4 text-sm">
                <ReviewRow label="Debit account" next={form.debitAccount} />
                <ReviewRow label="Phone number" next={form.phoneNumber} />
                <ReviewRow label="Total amount" current={formatMoney(selected.total_amount)} next={formatMoney(toNumber(form.totalAmount))} />
                <ReviewRow label="Installment amount" current={formatMoney(selected.installment_amount)} next={formatMoney(toNumber(form.installmentAmount))} />
                <ReviewRow label="Start date" current={toDateInput(selected.start_date)} next={form.startDate} />
                <ReviewRow label="End date" current={toDateInput(selected.end_date)} next={form.endDate} />
                <ReviewRow
                  label="Frequency"
                  current={`${selected.frequency} ${(selected.frequency_type || '').toUpperCase()}`}
                  next={`${form.frequency} ${form.frequencyType.toUpperCase()}`}
                />
                <ReviewRow label="Bill details" next={form.billDetails} />
              </div>
              <div className="flex justify-end gap-3 pt-2">
                <button type="button" onClick={() => setStep('form')} disabled={submitting} className="bg-gray-500 text-white py-3 px-6 rounded-lg disabled:opacity-60">
                  Back
                </button>
                <button type="button" onClick={submit} disabled={submitting} className="bg-indigo-600 text-white py-3 px-6 rounded-lg flex items-center justify-center disabled:opacity-60">
                  {submitting && (
                    <svg className="animate-spin h-5 w-5 mr-2 text-white" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
                      <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4"></circle>
                      <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8v8z"></path>
                    </svg>
                  )}
                  Submit
                </button>
              </div>
            </div>
          ) : (
            <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-6 space-y-5">
              {currentTile}
              <h2 className="text-lg font-semibold text-gray-900 dark:text-gray-100">New terms</h2>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <div>
                  <label className={labelClass} htmlFor="restructure_account">Debit account</label>
                  <input id="restructure_account" name="debitAccount" value={form.debitAccount} className={readOnlyClass} readOnly />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_phone">Phone number</label>
                  <input id="restructure_phone" name="phoneNumber" value={form.phoneNumber} className={readOnlyClass} readOnly />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_total">New total amount *</label>
                  <input id="restructure_total" name="totalAmount" value={form.totalAmount} onChange={change} autoComplete="off" className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_installment">New installment amount *</label>
                  <input id="restructure_installment" name="installmentAmount" value={form.installmentAmount} onChange={change} autoComplete="off" className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_start">Start date *</label>
                  <input id="restructure_start" name="startDate" type="date" value={form.startDate} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_end">End date *</label>
                  <input id="restructure_end" name="endDate" type="date" value={form.endDate} onChange={change} className={inputClass} />
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_frequency">Frequency *</label>
                  <select id="restructure_frequency" name="frequency" value={form.frequency} onChange={change} className={inputClass}>
                    <option value="1">1</option>
                    <option value="2">2</option>
                    <option value="3">3</option>
                    <option value="4">4</option>
                  </select>
                </div>
                <div>
                  <label className={labelClass} htmlFor="restructure_frequency_type">Frequency type</label>
                  <select id="restructure_frequency_type" name="frequencyType" value={form.frequencyType} onChange={change} className={inputClass}>
                    <option value="monthly">Monthly</option>
                    <option value="weekly">Weekly</option>
                    <option value="daily">Daily</option>
                  </select>
                </div>
                <div className="md:col-span-2">
                  <label className={labelClass} htmlFor="restructure_bill">Bill details</label>
                  <input id="restructure_bill" name="billDetails" maxLength={255} value={form.billDetails} onChange={change} autoComplete="off" className={inputClass} />
                </div>
              </div>
              <div className="flex justify-end gap-3 pt-2">
                <button type="button" onClick={() => { setSelected(null); setForm(null); }} className="bg-gray-500 text-white py-3 px-6 rounded-lg">
                  Cancel
                </button>
                <button type="button" onClick={next} className="bg-indigo-600 text-white py-3 px-6 rounded-lg">
                  Next
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
