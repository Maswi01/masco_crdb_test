import React, { useEffect, useMemo, useState } from 'react';
import { Search, User } from 'lucide-react';
import Swal from 'sweetalert2';
import { fetchCustomers, createMandate, formatApiErrorMessage } from '../api';
import { useApp } from '../context/AppContext';

export function RequestDirectDebit() {
    const [submitting, setSubmitting] = useState(false);
  const { user, authToken } = useApp();
  const [step, setStep] = useState('select'); // 'select' | 'form' | 'review'
  const [selectedCustomer, setSelectedCustomer] = useState(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [customers, setCustomers] = useState([]);

  useEffect(() => {
    let mounted = true;
    const load = async () => {
      try {
        const data = await fetchCustomers(authToken);
        if (!mounted) return;
        setCustomers(data || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load customers for direct debit', err);
      }
    };
    load();
    return () => {
      mounted = false;
    };
  }, []);
  const [formData, setFormData] = useState({
    totalAmount: '',
    installmentAmount: '',
    startDate: '',
    endDate: '',
    frequency: '1',
    frequencyType: 'monthly',
    billDetails: 'Loan repayment via CRDB Direct Debit',
    accountNumber: '',
    phoneNumber: '',
  });

  const userBranchName = user?.branchName || user?.branch_name || user?.branch;
  const userHasAllBranches = user?.has_all_branches === true;
  const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];

  const visibleCustomers = useMemo(() => {
    if (!customers) return [];
    
    // User has access to all branches
    if (userHasAllBranches) return customers;
    
    // User has specific branch IDs (Zonal) - need to filter by branch
    if (userBranchIds.length > 0) {
      return customers.filter((customer) => {
        const custBranchId = customer.branch_id || customer.branchId;
        // Filter by branch ID if available
        if (custBranchId) {
          return userBranchIds.includes(custBranchId);
        }
        // Fallback to branch name matching
        const custBranchName = customer.branchName || customer.branch_name || customer.branch;
        return custBranchName === userBranchName;
      });
    }
    
    // User sees only their own branch
    if (userBranchName) {
      return customers.filter((customer) => {
        const branch = customer.branchName || customer.branch_name || customer.branch;
        return branch === userBranchName;
      });
    }
    
    return [];
  }, [customers, userBranchName, userHasAllBranches, userBranchIds]);

  const filteredCustomers = visibleCustomers.filter((customer) => {
    const firstName = customer.firstName || customer.first_name;
    const surname = customer.surname;
    const check = customer.checkNumber || customer.check_number || '';

    const fullName = `${firstName || ''} ${surname || ''}`.trim().toLowerCase();
    const term = searchTerm.toLowerCase();

    return fullName.includes(term) || check.toLowerCase().includes(term);
  });

  const handleCustomerSelect = (customer) => {
    setSelectedCustomer(customer);
    setFormData((prev) => ({
      ...prev,
      accountNumber: customer.accountNumber || customer.account_number || '',
      phoneNumber: customer.phoneNumber || customer.phone_number || '',
    }));
    setStep('form');
  };

  const handleChange = (e) => {
    const { name, value } = e.target;

    // Format amount fields with thousand separators while keeping plain numeric value for backend
    if (name === 'totalAmount' || name === 'installmentAmount') {
      const numeric = value.replace(/[^0-9]/g, '');
      setFormData({
        ...formData,
        [name]: numeric.replace(/\B(?=(\d{3})+(?!\d))/g, ','),
      });
      return;
    }

    setFormData({ ...formData, [name]: value });
  };

  const handleNext = () => {
    if (!selectedCustomer) {
      Swal.fire({
        icon: 'warning',
        title: 'No customer selected',
        text: 'Please select a customer first.',
      });
      return;
    }

    const { totalAmount, installmentAmount, startDate, endDate, frequency, frequencyType } = formData;
    if (!totalAmount || !installmentAmount || !startDate || !endDate || !frequency || !frequencyType) {
      Swal.fire({
        icon: 'warning',
        title: 'Missing fields',
        text: 'Please fill in all required fields.',
      });
      return;
    }

    setStep('review');
  };

  const handleSubmit = async () => {
    if (!selectedCustomer) {
      Swal.fire({
        icon: 'warning',
        title: 'No customer selected',
        text: 'Please select a customer first.',
      });
      return;
    }

    const { totalAmount, installmentAmount, startDate, endDate, frequency, frequencyType } = formData;
    if (!totalAmount || !installmentAmount || !startDate || !endDate || !frequency || !frequencyType) {
      Swal.fire({
        icon: 'warning',
        title: 'Missing fields',
        text: 'Please fill in all required fields.',
      });
      return;
    }

    setSubmitting(true);

    try {
      // Convert date from yyyy-MM-dd (HTML date input) to dd-MM-yyyy for CRDB
      const formatDate = (iso) => {
        if (!iso) return '';
        const [yyyy, mm, dd] = iso.split('-');
        if (!yyyy || !mm || !dd) return iso;
        return `${dd}-${mm}-${yyyy}`;
      };

      const result = await createMandate({
        customerId: selectedCustomer.id,
        totalAmount: Number(totalAmount.replace(/,/g, '')),
        installmentAmount: Number(installmentAmount.replace(/,/g, '')),
        startDate: formatDate(startDate),
        endDate: formatDate(endDate),
        frequency: Number(frequency),
        frequencyType: frequencyType.toUpperCase(),
        billDetails: formData.billDetails,
        phoneNumber: formData.phoneNumber,
        debitAccount: formData.accountNumber,
      }, authToken);

      const status = String(result?.status || '').trim().toLowerCase();
      const backendMessage = result?.crdb_message || result?.message || '';
      const responseHeader = result?.ResponseHeader || {};
      const responseStatus = String(responseHeader?.StatusMessage || responseHeader?.StatusDesc || '').trim().toLowerCase();
      const responseCode = Number(responseHeader?.StatusCode ?? 0);
      const errorCode = String(responseHeader?.ErrorCode || '').trim();
      const errorMessage = String(responseHeader?.ErrorMessage || '').trim();

      const explicitFailure =
        status === 'failed' ||
        status === 'error' ||
        status === 'rejected' ||
        responseStatus === 'failed' ||
        responseStatus === 'error' ||
        responseStatus === 'rejected' ||
        Boolean(errorCode) ||
        Boolean(errorMessage);

      const knownSuccessSignal =
        status === 'success' ||
        status === 'successful' ||
        responseStatus === 'success' ||
        responseStatus === 'successful' ||
        responseStatus === 'ok' ||
        Number.isFinite(responseCode) && (responseCode === 0 || responseCode === 200 || responseCode === 201 || responseCode === 1000) ||
        Boolean(result?.request_id);

      // Backend now only returns SUCCESS on real CRDB success.
      // Any network/CRDB failure comes back as a non-2xx HTTP status
      // and will be handled in the catch block below.
      if (!explicitFailure && knownSuccessSignal) {
        await Swal.fire({
          icon: 'success',
          title: 'Mandate successfully created',
          text: backendMessage || 'Direct Debit mandate created successfully.',
        });
        setStep('select');
        setSelectedCustomer(null);
        setFormData({
          totalAmount: '',
          installmentAmount: '',
          startDate: '',
          endDate: '',
          frequency: '1',
          frequencyType: 'monthly',
          billDetails: 'Loan repayment via CRDB Direct Debit',
          accountNumber: '',
          phoneNumber: '',
        });
      } else {
        const responseError = new Error('Mandate request failed');
        responseError.payload = result;
        throw responseError;
      }
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Failed to create mandate', err);

      const text = formatApiErrorMessage(err, 'Failed to create mandate. Please try again.');
      const action = await Swal.fire({
        icon: 'error',
        title: 'Mandate request failed',
        text,
        showCancelButton: true,
        confirmButtonText: 'Retry',
        cancelButtonText: 'Back to form',
      });

      if (action.isConfirmed) {
        setTimeout(() => handleSubmit(), 0);
      } else {
        setStep('form');
      }
    } finally {
      setSubmitting(false);
    }
  };

  if (step === 'select') {
    return (
      <div className="w-full">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-8">
          <h1 className="text-3xl font-bold mb-6 text-gray-900 dark:text-gray-100">Select Customer</h1>
          <div className="relative mb-6">
            <Search className="absolute left-3 top-3 w-5 h-5 text-gray-400" />
            <input
              id="directdebit_search"
              name="directdebit_search"
              type="text"
              placeholder="Search..."
              value={searchTerm}
              onChange={(e) => setSearchTerm(e.target.value)}
              autoComplete="off"
              className="w-full pl-10 pr-4 py-3 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <div className="space-y-3 max-h-96 overflow-auto">
            {filteredCustomers.map((customer) => (
              <div
                key={customer.id}
                className="p-4 bg-teal-50 dark:bg-teal-900 rounded-lg border border-teal-200 cursor-pointer hover:shadow-md flex items-center justify-between"
              >
                <div>
                  <h3 className="font-semibold text-gray-900 dark:text-gray-100">
                    {(customer.firstName || customer.first_name) || ''} {customer.surname}
                  </h3>
                  <p className="text-sm text-gray-700 dark:text-gray-200">
                    Check: {customer.checkNumber || customer.check_number} | Branch: {customer.branchName || customer.branch_name}
                  </p>
                </div>
                <button
                  onClick={() => handleCustomerSelect(customer)}
                  className="mt-2 px-4 py-2 bg-teal-600 text-white rounded hover:bg-teal-700"
                >
                  Select
                </button>
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }

  if (step === 'review') {
    return (
      <div className="w-full">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-8 space-y-6">
          <h1 className="text-3xl font-bold mb-2 text-gray-900 dark:text-gray-100">Review Direct Debit Request</h1>
          {selectedCustomer && (
            <div className="p-4 rounded-lg bg-teal-50 dark:bg-teal-900 text-sm text-gray-800 dark:text-gray-100 flex items-center gap-4">
              <User className="w-5 h-5 text-teal-700" />
              <div>
                <p className="font-semibold">
                  {(selectedCustomer.firstName || selectedCustomer.first_name) || ''} {selectedCustomer.surname}
                </p>
                <p>
                  Check Number: {selectedCustomer.checkNumber || selectedCustomer.check_number}
                </p>
                <p>
                  Branch: {selectedCustomer.branchName || selectedCustomer.branch_name}
                </p>
              </div>
            </div>
          )}

          <p className="text-sm text-gray-700 dark:text-gray-300">
            Please review all details carefully before submitting this mandate to CRDB.
          </p>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4 text-sm text-gray-800 dark:text-gray-100">
            <div>
              <div className="text-gray-500 text-xs mb-1">Account Number</div>
              <div className="font-medium">{formData.accountNumber}</div>
            </div>
            <div>
              <div className="text-gray-500 text-xs mb-1">Phone Number</div>
              <div className="font-medium">{formData.phoneNumber}</div>
            </div>
            <div>
              <div className="text-gray-500 text-xs mb-1">Total Amount</div>
              <div className="font-medium">{formData.totalAmount}</div>
            </div>
            <div>
              <div className="text-gray-500 text-xs mb-1">Installment Amount</div>
              <div className="font-medium">{formData.installmentAmount}</div>
            </div>
            <div>
              <div className="text-gray-500 text-xs mb-1">Start Date</div>
              <div className="font-medium">{formData.startDate}</div>
            </div>
            <div>
              <div className="text-gray-500 text-xs mb-1">End Date</div>
              <div className="font-medium">{formData.endDate}</div>
            </div>
            <div>
              <div className="text-gray-500 text-xs mb-1">Frequency</div>
              <div className="font-medium">{formData.frequency} {formData.frequencyType.toUpperCase()}</div>
            </div>
            <div className="md:col-span-2">
              <div className="text-gray-500 text-xs mb-1">Bill Details</div>
              <div className="font-medium wrap-break-word">{formData.billDetails}</div>
            </div>
          </div>

          <div className="flex justify-end gap-3 pt-4">
            <button
              onClick={() => setStep('form')}
              className="bg-gray-500 text-white py-3 px-6 rounded-lg"
              disabled={submitting}
            >
              Back
            </button>
            <button
              onClick={handleSubmit}
              className="bg-teal-600 text-white py-3 px-6 rounded-lg flex items-center justify-center"
              disabled={submitting}
            >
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
      </div>
    );
  }

  return (
    <div className="w-full">
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-8 space-y-6">
        <h1 className="text-3xl font-bold mb-2 text-gray-900 dark:text-gray-100">Request Direct Debit</h1>
        {selectedCustomer && (
          <div className="p-4 rounded-lg bg-teal-50 dark:bg-teal-900 text-sm text-gray-800 dark:text-gray-100 flex items-center gap-4">
            <User className="w-5 h-5 text-teal-700" />
            <div>
              <p className="font-semibold">
                {(selectedCustomer.firstName || selectedCustomer.first_name) || ''} {selectedCustomer.surname}
              </p>
              <p>
                Check Number: {selectedCustomer.checkNumber || selectedCustomer.check_number}
              </p>
              <p>
                Branch: {selectedCustomer.branchName || selectedCustomer.branch_name}
              </p>
            </div>
          </div>
        )}

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label htmlFor="accountNumber" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Account Number
            </label>
            <input
              id="accountNumber"
              name="accountNumber"
              value={formData.accountNumber}
              onChange={handleChange}
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
              readOnly
            />
          </div>
          <div>
            <label htmlFor="phoneNumber" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Phone Number
            </label>
            <input
              id="phoneNumber"
              name="phoneNumber"
              value={formData.phoneNumber}
              onChange={handleChange}
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
              readOnly
            />
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label htmlFor="totalAmount" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Total Amount *
            </label>
            <input
              id="totalAmount"
              name="totalAmount"
              value={formData.totalAmount}
              onChange={handleChange}
              autoComplete="off"
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <div>
            <label htmlFor="installmentAmount" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Installment Amount *
            </label>
            <input
              id="installmentAmount"
              name="installmentAmount"
              value={formData.installmentAmount}
              onChange={handleChange}
              autoComplete="off"
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <div>
            <label htmlFor="startDate" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Start Date *
            </label>
            <input
              id="startDate"
              type="date"
              name="startDate"
              value={formData.startDate}
              onChange={handleChange}
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
          <div>
            <label htmlFor="endDate" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              End Date *
            </label>
            <input
              id="endDate"
              type="date"
              name="endDate"
              value={formData.endDate}
              onChange={handleChange}
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <label htmlFor="frequency" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Frequency *
            </label>
            <select
              id="frequency"
              name="frequency"
              value={formData.frequency}
              onChange={handleChange}
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            >
              <option value="1">1</option>
              <option value="2">2</option>
              <option value="3">3</option>
              <option value="4">4</option>
            </select>
          </div>
          <div>
            <label htmlFor="frequencyType" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Frequency Type
            </label>
            <select
              id="frequencyType"
              name="frequencyType"
              value={formData.frequencyType}
              onChange={handleChange}
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            >
              <option value="monthly">Monthly</option>
              <option value="weekly">Weekly</option>
              <option value="daily">Daily</option>
            </select>
          </div>
          <div className="md:col-span-3">
            <label htmlFor="billDetails" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
              Bill Details
            </label>
            <input
              id="billDetails"
              name="billDetails"
              value={formData.billDetails}
              onChange={handleChange}
              autoComplete="off"
              className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
            />
          </div>
        </div>

        <div className="flex justify-end gap-3 pt-4">
          <button onClick={() => setStep('select')} className="bg-gray-500 text-white py-3 px-6 rounded-lg">
            Back
          </button>
          <button onClick={handleNext} className="bg-teal-600 text-white py-3 px-6 rounded-lg">
            Next
          </button>
        </div>
      </div>
    </div>
  );
}
