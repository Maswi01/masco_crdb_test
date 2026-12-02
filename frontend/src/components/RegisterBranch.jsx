import React, { useState } from 'react';
import { Building2, Phone, MapPin } from 'lucide-react';
import Swal from 'sweetalert2';
import { createBranch } from '../api';
import { useApp } from '../context/AppContext';

export function RegisterBranch() {
  const { setCurrentPage, authToken } = useApp();
  const [formData, setFormData] = useState({
    branch_name: '',
    branch_code: '',
    location: '',
    contact_phone: '',
  });

  const handleChange = (e) => {
    setFormData({ ...formData, [e.target.name]: e.target.value });
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    if (!formData.branch_name || !formData.branch_code) {
      Swal.fire({
        icon: 'warning',
        title: 'Missing information',
        text: 'Branch name and code are required.',
      });
      return;
    }

    try {
      await createBranch(formData, authToken);
      Swal.fire({
        icon: 'success',
        title: 'Branch registered',
        text: 'Branch registered successfully!',
      }).then(() => {
        setCurrentPage('branches');
      });
    } catch (err) {
      Swal.fire({
        icon: 'error',
        title: 'Failed to register branch',
        text: err.message,
      });
    }
  };

  return (
    <div className="min-h-[calc(100vh-4rem)] w-full">
      <div className="w-full bg-white dark:bg-gray-800 rounded-lg shadow-xl p-8">
        <div className="flex items-center gap-3 mb-6">
          <Building2 className="w-8 h-8 text-indigo-600" />
          <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Register Branch</h1>
        </div>
        <form onSubmit={handleSubmit} className="space-y-6">
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label htmlFor="branch_name" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
                Branch Name
              </label>
              <input
                id="branch_name"
                type="text"
                name="branch_name"
                value={formData.branch_name}
                onChange={handleChange}
                autoComplete="off"
                spellCheck="false"
                onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                className="w-full px-3 py-2 border rounded-lg dark:bg-gray-700"
                required
              />
            </div>
            <div>
              <label htmlFor="branch_code" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
                Branch Code
              </label>
              <input
                id="branch_code"
                type="text"
                name="branch_code"
                value={formData.branch_code}
                onChange={handleChange}
                autoComplete="off"
                spellCheck="false"
                onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                className="w-full px-3 py-2 border rounded-lg dark:bg-gray-700"
                required
              />
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label htmlFor="location" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
                Location
              </label>
              <div className="relative">
                <MapPin className="w-4 h-4 text-gray-400 absolute left-3 top-3" />
                <input
                  id="location"
                  type="text"
                  name="location"
                  value={formData.location}
                  onChange={handleChange}
                  autoComplete="off"
                  spellCheck="false"
                  onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                  className="w-full pl-9 pr-3 py-2 border rounded-lg dark:bg-gray-700"
                />
              </div>
            </div>
            <div>
              <label htmlFor="contact_phone" className="block text-sm font-medium text-gray-700 dark:text-gray-200 mb-1">
                Contact Phone
              </label>
              <div className="relative">
                <Phone className="w-4 h-4 text-gray-400 absolute left-3 top-3" />
                <input
                  id="contact_phone"
                  type="text"
                  name="contact_phone"
                  value={formData.contact_phone}
                  onChange={handleChange}
                  autoComplete="off"
                  spellCheck="false"
                  onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
                  className="w-full pl-9 pr-3 py-2 border rounded-lg dark:bg-gray-700"
                />
              </div>
            </div>
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              className="px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold"
            >
              Save branch
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
