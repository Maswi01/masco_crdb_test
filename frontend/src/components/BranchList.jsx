import React, { useEffect, useState } from 'react';
import { Building2, Phone, MapPin, Plus, Search } from 'lucide-react';
import Swal from 'sweetalert2';
import { fetchBranches, isUserBusy } from '../api';
import { useApp } from '../context/AppContext';

export function BranchList() {
  const { setCurrentPage, authToken } = useApp();
  const [branches, setBranches] = useState([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const load = async (silent = false) => {
      try {
        if (!silent) setLoading(true);
        setError('');
        const data = await fetchBranches(authToken);
        setBranches(data || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load branches', err);
        setError('Failed to load branches');
      } finally {
        if (!silent) setLoading(false);
      }
    };
    load();
    // Background auto-refresh every 10 seconds (silent; paused while typing)
    const interval = setInterval(() => { if (!isUserBusy()) load(true); }, 10000);
    return () => clearInterval(interval);
  }, [authToken]);

  const filtered = branches.filter((b) => {
    const term = search.toLowerCase();
    if (!term) return true;
    return (
      b.branch_name.toLowerCase().includes(term) ||
      (b.branch_code || '').toLowerCase().includes(term) ||
      (b.location || '').toLowerCase().includes(term)
    );
  });

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <Building2 className="w-8 h-8 text-indigo-600" />
          <div>
            <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Branches</h1>
            <p className="text-gray-600 dark:text-gray-400 text-sm">
              List and manage CRDB branches.
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={() => setCurrentPage('registerBranch')}
          className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-indigo-600 text-white text-sm font-semibold hover:bg-indigo-700"
        >
          <Plus className="w-4 h-4" />
          Register branch
        </button>
      </div>

      <div className="flex justify-end">
        <div className="relative w-full md:w-72">
          <span className="absolute inset-y-0 left-0 pl-3 flex items-center text-gray-400">
            <Search className="w-4 h-4" />
          </span>
          <input
            id="branchlist_search"
            name="branchlist_search"
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full pl-9 pr-3 py-2 border rounded-lg text-sm dark:bg-gray-800 dark:border-gray-700"
            placeholder="Search by name, code or location"
          />
        </div>
      </div>

      <div className="bg-white dark:bg-gray-800 rounded-lg shadow overflow-x-auto">
        {loading && (
          <div className="p-4 text-sm text-gray-500 dark:text-gray-400">Loading branches...</div>
        )}
        {error && !loading && (
          <div className="p-4 text-sm text-red-600 dark:text-red-400">{error}</div>
        )}
        <table className="w-full min-w-[700px]">
          <thead className="bg-gray-50 dark:bg-gray-700">
            <tr>
              <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                S/N
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Branch
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Code
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Location
              </th>
              <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                Contact
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-200 dark:divide-gray-700">
            {filtered.map((b, index) => (
              <tr key={b.id}>
                <td className="px-4 py-4 text-sm text-gray-700 dark:text-gray-200">{index + 1}</td>
                <td className="px-6 py-4 text-sm text-gray-900 dark:text-gray-100">
                  {b.branch_name}
                </td>
                <td className="px-6 py-4 text-sm text-gray-700 dark:text-gray-200">
                  {b.branch_code || '-'}
                </td>
                <td className="px-6 py-4 text-sm text-gray-700 dark:text-gray-200">
                  {b.location || '-'}
                </td>
                <td className="px-6 py-4 text-sm text-gray-700 dark:text-gray-200">
                  {b.contact_phone || '-'}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
