import React, { useEffect, useState } from 'react';
import { ArrowLeft, User } from 'lucide-react';
import Swal from 'sweetalert2';
import { createCustomer, fetchBranches, updateCustomer } from '../api';
import { useApp } from '../context/AppContext';

export function RegisterCustomer() {
  const { setCurrentPage, authToken, user, pageParams } = useApp();
  const editCustomer = pageParams?.editCustomer;
  const isEditMode = !!editCustomer?.id;

  const emptyFormData = {
    firstName: '',
    middleName: '',
    surname: '',
    checkNumber: '',
    accountNumber: '',
    phoneNumber: '',
    branchId: '',
  };

  const [formData, setFormData] = useState(emptyFormData);

  const [branches, setBranches] = useState([]);
  const [loadingBranches, setLoadingBranches] = useState(false);

  useEffect(() => {
    const load = async () => {
      try {
        setLoadingBranches(true);
        const data = await fetchBranches(authToken);
        const all = data || [];

        const hasAll = user?.has_all_branches === true;
        const allowed = Array.isArray(user?.branch_ids) ? user.branch_ids : [];
        let filtered = all;

        if (hasAll) {
          filtered = all;
        } else if (allowed.length > 0) {
          filtered = all.filter((b) => allowed.includes(b.id));
        } else if (user?.branchId) {
          filtered = all.filter((b) => b.id === user.branchId);
        }

        setBranches(filtered);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load branches', err);
        Swal.fire({ icon: 'error', title: 'Failed to load branches', text: err.message });
      } finally {
        setLoadingBranches(false);
      }
    };

    load();
  }, [authToken, user]);

  useEffect(() => {
    if (!isEditMode) {
      setFormData(emptyFormData);
      return;
    }

    setFormData({
      firstName: editCustomer.firstName || editCustomer.first_name || '',
      middleName: editCustomer.middleName || editCustomer.middle_name || '',
      surname: editCustomer.surname || '',
      checkNumber: editCustomer.checkNumber || editCustomer.check_number || '',
      accountNumber: editCustomer.accountNumber || editCustomer.account_number || '',
      phoneNumber: editCustomer.phoneNumber || editCustomer.phone_number || editCustomer.phone || '',
      branchId: String(editCustomer.branchId || editCustomer.branch_id || ''),
    });
  }, [isEditMode, editCustomer]);

  useEffect(() => {
    if (branches.length === 1 && !formData.branchId) {
      setFormData((prev) => ({ ...prev, branchId: String(branches[0].id) }));
    }
  }, [branches, formData.branchId]);

  const toUpperSafe = (value) => (typeof value === 'string' ? value.toUpperCase() : value);
  const singleBranch = branches.length === 1;

  const handleChange = (e) => {
    const { name, value } = e.target;

    if (name === 'phoneNumber') {
      let normalized = value.replace(/\D/g, '');
      const previousValue = formData.phoneNumber || '';

      if (normalized.length > previousValue.replace(/\D/g, '').length) {
        if (!normalized.startsWith('255')) {
          if (normalized.startsWith('0')) {
            normalized = `255${normalized.slice(1)}`;
          } else if (normalized.length > 0) {
            normalized = `255${normalized}`;
          } else {
            normalized = '255';
          }
        }
      }

      setFormData({ ...formData, [name]: normalized });
      return;
    }

    if (name === 'branchId') {
      setFormData({ ...formData, [name]: value });
      return;
    }

    setFormData({ ...formData, [name]: toUpperSafe(value) });
  };

  const handleSubmit = async () => {
    if (!formData.firstName || !formData.middleName || !formData.surname || !formData.checkNumber || !formData.accountNumber || !formData.branchId) {
      Swal.fire({
        icon: 'warning',
        title: 'Missing information',
        text: 'Please fill all required fields: First Name, Middle Name, Surname, Check Number, Account Number, and Branch.',
      });
      return;
    }

    let phone = (formData.phoneNumber || '').replace(/\s+/g, '');

    if (phone.startsWith('0')) {
      phone = `255${phone.slice(1)}`;
    }

    let rest = phone.startsWith('255') ? phone.slice(3) : phone;
    rest = rest.replace(/\D/g, '');

    if (rest.length !== 9) {
      Swal.fire({
        icon: 'warning',
        title: 'Invalid phone number',
        text: 'Phone number must have exactly 9 digits after 255.',
      });
      return;
    }

    phone = `255${rest}`;

    try {
      if (isEditMode) {
        const payload = {
          first_name: toUpperSafe(formData.firstName),
          middle_name: toUpperSafe(formData.middleName),
          surname: toUpperSafe(formData.surname),
          check_number: toUpperSafe(formData.checkNumber),
          account_number: toUpperSafe(formData.accountNumber),
          phone_number: phone,
          branch_id: Number(formData.branchId),
        };

        await updateCustomer(editCustomer.id, payload, authToken);

        Swal.fire({
          icon: 'success',
          title: 'Customer updated',
          text: 'Customer updated successfully!',
        }).then(() => {
          setCurrentPage('customerList');
        });
        return;
      }

      const payload = {
        first_name: toUpperSafe(formData.firstName),
        middle_name: toUpperSafe(formData.middleName),
        surname: toUpperSafe(formData.surname),
        check_number: toUpperSafe(formData.checkNumber),
        account_number: toUpperSafe(formData.accountNumber),
        phone_number: phone,
        branch_id: Number(formData.branchId),
      };

      await createCustomer(payload, authToken);

      Swal.fire({
        icon: 'success',
        title: 'Customer registered',
        text: 'Customer registered successfully!',
      }).then(() => {
        setCurrentPage('customerList');
      });
    } catch (err) {
      Swal.fire({
        icon: 'error',
        title: isEditMode ? 'Failed to update customer' : 'Failed to register customer',
        text: err?.message || (isEditMode
          ? 'An error occurred while updating the customer.'
          : 'An error occurred while registering the customer.'),
      });
    }
  };

  return (
    <div className="min-h-[calc(100vh-4rem)] flex items-center justify-center">
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow-xl p-8">
        <div className="flex items-center gap-3 mb-6">
          <button
            type="button"
            onClick={() => setCurrentPage('customerList')}
            className="inline-flex items-center gap-1 px-2 py-1 rounded-md border border-gray-300 dark:border-gray-600 text-xs font-semibold text-gray-700 dark:text-gray-200 hover:bg-gray-100 dark:hover:bg-gray-700"
            title="Back to customer list"
          >
            <ArrowLeft className="w-3.5 h-3.5" />
            Back
          </button>
          <User className="w-8 h-8 text-indigo-600" />
          <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">{isEditMode ? 'Edit Customer' : 'Register Customer'}</h1>
        </div>

        <div className="space-y-4">
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div>
              <label htmlFor="firstName" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">First Name *</label>
              <input
                id="firstName"
                type="text"
                name="firstName"
                value={formData.firstName}
                onChange={handleChange}
                className="w-full px-4 py-2 border rounded-lg bg-white dark:bg-gray-700"
              />
            </div>
            <div>
              <label htmlFor="middleName" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">Middle Name *</label>
              <input
                id="middleName"
                type="text"
                name="middleName"
                value={formData.middleName}
                onChange={handleChange}
                className="w-full px-4 py-2 border rounded-lg bg-white dark:bg-gray-700"
              />
            </div>
            <div>
              <label htmlFor="surname" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">Surname *</label>
              <input
                id="surname"
                type="text"
                name="surname"
                value={formData.surname}
                onChange={handleChange}
                className="w-full px-4 py-2 border rounded-lg bg-white dark:bg-gray-700"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
            <div>
              <label htmlFor="checkNumber" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">Check Number *</label>
              <input
                id="checkNumber"
                type="text"
                name="checkNumber"
                value={formData.checkNumber}
                onChange={handleChange}
                autoComplete="off"
                spellCheck="false"
                data-lpignore="true"
                data-form-type="other"
                onInput={(e) => e.target.setAttribute('autocomplete', 'off')}
                onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
              />
            </div>
            <div>
              <label htmlFor="accountNumber" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">Account Number *</label>
              <input
                id="accountNumber"
                type="text"
                name="accountNumber"
                value={formData.accountNumber}
                onChange={handleChange}
                autoComplete="off"
                spellCheck="false"
                data-lpignore="true"
                data-form-type="other"
                onInput={(e) => e.target.setAttribute('autocomplete', 'off')}
                onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                className="w-full px-4 py-2 border rounded-lg dark:bg-gray-700"
              />
            </div>
            <div>
              <label htmlFor="phoneNumber" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">Phone Number</label>
              <input
                id="phoneNumber"
                type="tel"
                name="phoneNumber"
                inputMode="numeric"
                value={formData.phoneNumber}
                onChange={handleChange}
                autoComplete="new-password"
                spellCheck="false"
                data-lpignore="true"
                data-form-type="other"
                onInput={(e) => {
                  e.target.setAttribute('autocomplete', 'new-password');
                  e.target.setAttribute('data-lpignore', 'true');
                }}
                className="w-full px-4 py-2 border rounded-lg bg-white dark:bg-gray-700"
              />
            </div>
            <div>
              <label htmlFor="branchId" className="block text-sm font-semibold text-gray-700 dark:text-gray-300 mb-1.5">Branch *</label>
              {singleBranch ? (
                <input
                  id="branchId"
                  type="text"
                  value={branches[0]?.branch_name || ''}
                  readOnly
                  className="w-full px-4 py-2 border rounded-lg bg-gray-100 dark:bg-gray-700 cursor-not-allowed"
                />
              ) : (
                <select
                  id="branchId"
                  name="branchId"
                  value={formData.branchId}
                  onChange={handleChange}
                  className="w-full px-4 py-2 border rounded-lg bg-white dark:bg-gray-700"
                >
                  <option value="" disabled>
                    {loadingBranches ? 'Loading...' : 'Select Branch *'}
                  </option>
                  {branches.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.branch_name}
                    </option>
                  ))}
                </select>
              )}
            </div>
          </div>

          <div className="flex justify-center">
            <button
              onClick={handleSubmit}
              className="bg-indigo-600 text-white py-2 px-6 rounded-lg font-semibold hover:bg-indigo-700"
            >
              {isEditMode ? 'Update Customer' : 'Register Customer'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
