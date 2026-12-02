import React, { useEffect, useMemo, useState } from 'react';
import { fetchMandates, fetchPayments, fetchBranches } from '../api';
import { useApp } from '../context/AppContext';

export function Reports({ mode = 'mandates' }) {
  const { user, authToken } = useApp();
  const [mandateFilter, setMandateFilter] = useState('all');
  const [paymentFilter, setPaymentFilter] = useState('all');
  const [branchFilter, setBranchFilter] = useState('all');
  const [searchTerm, setSearchTerm] = useState('');
  const [fromDate, setFromDate] = useState('');
  const [toDate, setToDate] = useState('');
  const [mandatePage, setMandatePage] = useState(1);
  const [paymentPage, setPaymentPage] = useState(1);
  const [rowsPerPage, setRowsPerPage] = useState(10);

  const [mandates, setMandates] = useState([]);
  const [payments, setPayments] = useState([]);
  const [branches, setBranches] = useState([]);

  const mandateStatusTabs = [
    { key: 'all', label: 'All' },
    { key: 'Active', label: 'Active' },
    { key: 'Rejected', label: 'Rejected' },
    { key: 'Waiting Approval', label: 'Waiting Approval' },
    { key: 'Cancelled', label: 'Cancelled' },
    { key: 'Fully Paid', label: 'Fully Paid' },
  ];

  const paymentStatusTabs = [
    { key: 'all', label: 'All' },
    { key: 'Successful', label: 'Successful' },
    { key: 'Failed', label: 'Failed' },
    { key: 'Insufficient Amount', label: 'Insufficient' },
  ];
  const loadReportsData = async () => {
    try {
      const [m, p] = await Promise.all([fetchMandates(authToken), fetchPayments(authToken)]);
      setMandates(m || []);
      setPayments(p || []);
    } catch (err) {
      // eslint-disable-next-line no-console
      console.error('Failed to load reports data', err);
    }
  };

  useEffect(() => {
    loadReportsData();
  }, []);

  const reportMode = mode === 'payments' ? 'payments' : 'mandates';

  // Load branches for mapping branch_ids -> branch names (Zonal restriction)
  useEffect(() => {
    let mounted = true;
    const loadBranches = async () => {
      try {
        const data = await fetchBranches(authToken);
        if (!mounted) return;
        setBranches(data || []);
      } catch (err) {
        // eslint-disable-next-line no-console
        console.error('Failed to load branches', err);
      }
    };
    loadBranches();
    return () => {
      mounted = false;
    };
  }, [authToken]);

  const userBranchName = (user?.branchName || user?.branch_name || '').toString();
  const userHasAllBranches = user?.has_all_branches === true;
  const userBranchIds = Array.isArray(user?.branch_ids) ? user.branch_ids : [];

  // Resolve allowed branch names based on user's access
  const allowedBranchNames = useMemo(() => {
    if (userHasAllBranches) return null; // null = unrestricted
    if (userBranchIds.length > 0) {
      const idToName = new Map();
      (branches || []).forEach((b) => {
        const name = b.branch_name || b.branchName || b.branch;
        if (name) idToName.set(String(b.id), name.toString());
      });
      const names = userBranchIds
        .map((id) => idToName.get(String(id)))
        .filter(Boolean);
      return new Set(names);
    }
    if (userBranchName) return new Set([userBranchName.toString()]);
    return new Set();
  }, [branches, userHasAllBranches, userBranchIds, userBranchName]);

  // Branch options sourced from master branches list, narrowed by allowed list
  const branchOptions = useMemo(() => {
    const names = (branches || [])
      .map((b) => (b.branch_name || b.branchName || b.branch || '').toString())
      .filter(Boolean);
    let all = Array.from(new Set(names)).sort();

    // If restricted, keep only allowed branch names
    if (allowedBranchNames instanceof Set) {
      all = all.filter((b) => allowedBranchNames.has(b));
    }

    return all;
  }, [branches, allowedBranchNames]);

  const isMandateFullyPaid = (mandate) => {
    const total = Number(mandate.totalAmount ?? mandate.total_amount ?? 0);
    if (!total) return false;
    const totalPaid = payments
      .filter((p) => p.status === 'Successful' && Number(p.mandate_id || p.mandateId) === mandate.id)
  .reduce((sum, p) => sum + Number(p.amount ?? 0), 0);
    return totalPaid >= total;
  };

  const normalizeDateOnly = (value) => {
    if (!value) return '';
    if (typeof value === 'string') return value.slice(0, 10);
    if (value instanceof Date) return value.toISOString().slice(0, 10);
    if (value.seconds) return new Date(value.seconds * 1000).toISOString().slice(0, 10);
    if (value.nanoseconds) return new Date(value.nanoseconds / 1_000_000).toISOString().slice(0, 10);
    return '';
  };

  const withinRange = (rawDate) => {
    if (!fromDate && !toDate) return true;
    const d = normalizeDateOnly(rawDate);
    if (!d) return false;
    if (fromDate && d < fromDate) return false;
    if (toDate && d > toDate) return false;
    return true;
  };

  const filteredMandates = useMemo(() => {
    const base =
      mandateFilter === 'all'
        ? mandates
        : mandateFilter === 'Fully Paid'
        ? mandates.filter((m) => isMandateFullyPaid(m))
        : mandates.filter((m) => m.status === mandateFilter);
    const term = searchTerm.toLowerCase();
    return base.filter((m) => {
      const dateField = m.created_at || m.createdAt || m.start_date || m.startDate;
      if (!withinRange(dateField)) return false;
      
      // Branch filtering: determine if user can see this mandate
      const mandateBranchName = (m.branchName || m.branch_name || m.branch || '').toString();
      let canSeeBranch = false;
      
      const isAllowedByUser =
        allowedBranchNames === null ||
        (allowedBranchNames instanceof Set && allowedBranchNames.has(mandateBranchName));

      if (userHasAllBranches) {
        // User sees all branches; then apply UI branch filter
        canSeeBranch = branchFilter === 'all' || mandateBranchName === branchFilter;
      } else if (userBranchIds.length > 0) {
        // Zonal: allow only assigned branches and then apply UI filter
        canSeeBranch = isAllowedByUser && (branchFilter === 'all' || mandateBranchName === branchFilter);
      } else if (userBranchName) {
        // User sees only their own branch
        canSeeBranch =
          mandateBranchName === userBranchName &&
          (branchFilter === 'all' || branchFilter === userBranchName);
      } else {
        // No branch access
        canSeeBranch = false;
      }
      
      if (!canSeeBranch) return false;
      
      if (!term) return true;
      const name = (m.customer_name || m.customerName || '').toLowerCase();
      const check = (m.check_number || m.checkNumber || '').toLowerCase();
      const branch = (m.branchName || m.branch_name || m.branch || '').toLowerCase();
      return name.includes(term) || check.includes(term) || branch.includes(term);
    });
  }, [mandates, mandateFilter, fromDate, toDate, payments, branchFilter, searchTerm, userHasAllBranches, userBranchIds, userBranchName, allowedBranchNames]);

  const filteredPayments = useMemo(() => {
    const base =
      paymentFilter === 'all'
        ? payments
        : payments.filter((p) => p.status === paymentFilter);
    const term = searchTerm.toLowerCase();
    return base.filter((p) => {
      if (!withinRange(p.payment_date || p.paymentDate || p.date)) return false;
      
      // Branch filtering: determine if user can see this payment
      const paymentBranchName = (p.branchName || p.branch_name || p.branch || '').toString();
      let canSeeBranch = false;
      
      const isAllowedByUser =
        allowedBranchNames === null ||
        (allowedBranchNames instanceof Set && allowedBranchNames.has(paymentBranchName));

      if (userHasAllBranches) {
        // User sees all branches; then apply UI branch filter
        canSeeBranch = branchFilter === 'all' || paymentBranchName === branchFilter;
      } else if (userBranchIds.length > 0) {
        // Zonal: allow only assigned branches and then apply UI filter
        canSeeBranch = isAllowedByUser && (branchFilter === 'all' || paymentBranchName === branchFilter);
      } else if (userBranchName) {
        // User sees only their own branch
        canSeeBranch =
          paymentBranchName === userBranchName &&
          (branchFilter === 'all' || branchFilter === userBranchName);
      } else {
        // No branch access
        canSeeBranch = false;
      }
      
      if (!canSeeBranch) return false;
      
      if (!term) return true;
      const name = (p.customer_name || p.customerName || '').toLowerCase();
      const check = (p.check_number || p.checkNumber || '').toLowerCase();
      const branch = (p.branchName || p.branch_name || p.branch || '').toLowerCase();
      return name.includes(term) || check.includes(term) || branch.includes(term);
    });
  }, [payments, paymentFilter, fromDate, toDate, branchFilter, searchTerm, userHasAllBranches, userBranchIds, userBranchName, allowedBranchNames]);

  const totalMandateInstallment = useMemo(
    () =>
      filteredMandates.reduce(
        (sum, m) => sum + Number(m.installmentAmount ?? m.installment_amount ?? 0),
        0
      ),
    [filteredMandates]
  );

  const totalMandateTotal = useMemo(
    () =>
      filteredMandates.reduce(
        (sum, m) => sum + Number(m.totalAmount ?? m.total_amount ?? 0),
        0
      ),
    [filteredMandates]
  );

  // Per-mandate payment summary for Office Reports (total, paid, remaining)
  const mandatePaymentSummary = useMemo(() => {
    const paidByMandate = {};
    payments.forEach((p) => {
      if (p.status !== 'Successful') return;
      const mid = Number(p.mandate_id ?? p.mandateId);
      if (!mid) return;
      const amount = Number(p.amount ?? 0);
      if (!amount) return;
      paidByMandate[mid] = (paidByMandate[mid] || 0) + amount;
    });

    const summary = {};
    mandates.forEach((m) => {
      const total = Number(m.totalAmount ?? m.total_amount ?? 0);
      const paid = paidByMandate[m.id] || 0;

      // Business rule: cancelled or rejected mandates should not
      // show any outstanding balance in reports, even if they
      // were not fully paid before cancellation/rejection.
      let remaining = 0;
      if (m.status !== 'Cancelled' && m.status !== 'Rejected') {
        remaining = Math.max(total - paid, 0);
      }

      summary[m.id] = { total, paid, remaining };
    });
    return summary;
  }, [mandates, payments]);

  const totalMandatePaid = useMemo(
    () =>
      filteredMandates.reduce((sum, m) => {
        const summary = mandatePaymentSummary[m.id];
        const paid = summary ? summary.paid : 0;
        return sum + Number(paid);
      }, 0),
    [filteredMandates, mandatePaymentSummary]
  );

  const totalMandateRemaining = useMemo(
    () =>
      filteredMandates.reduce((sum, m) => {
        const summary = mandatePaymentSummary[m.id];
        const remaining = summary
          ? summary.remaining
          : Number(m.totalAmount ?? m.total_amount ?? 0);
        return sum + Number(remaining);
      }, 0),
    [filteredMandates, mandatePaymentSummary]
  );

  const totalPaymentAmount = useMemo(
    () => filteredPayments.reduce((sum, p) => sum + Number(p.amount ?? 0), 0),
    [filteredPayments]
  );

  const mandateTotalPages = Math.max(1, Math.ceil(filteredMandates.length / rowsPerPage));
  const paymentTotalPages = Math.max(1, Math.ceil(filteredPayments.length / rowsPerPage));

  useEffect(() => {
    if (mandatePage > mandateTotalPages) {
      setMandatePage(mandateTotalPages);
    }
  }, [mandatePage, mandateTotalPages]);

  useEffect(() => {
    if (paymentPage > paymentTotalPages) {
      setPaymentPage(paymentTotalPages);
    }
  }, [paymentPage, paymentTotalPages]);

  const pagedMandates = useMemo(() => {
    const start = (mandatePage - 1) * rowsPerPage;
    return filteredMandates.slice(start, start + rowsPerPage);
  }, [filteredMandates, mandatePage, rowsPerPage]);

  const pagedPayments = useMemo(() => {
    const start = (paymentPage - 1) * rowsPerPage;
    return filteredPayments.slice(start, start + rowsPerPage);
  }, [filteredPayments, paymentPage, rowsPerPage]);

  const pageMandateInstallment = useMemo(
    () =>
      pagedMandates.reduce(
        (sum, m) => sum + Number(m.installmentAmount ?? m.installment_amount ?? 0),
        0
      ),
    [pagedMandates]
  );

  const pageMandateTotal = useMemo(
    () => pagedMandates.reduce((sum, m) => sum + Number(m.totalAmount ?? m.total_amount ?? 0), 0),
    [pagedMandates]
  );

  const pageMandatePaid = useMemo(
    () =>
      pagedMandates.reduce((sum, m) => {
        const summary = mandatePaymentSummary[m.id];
        return sum + Number(summary?.paid ?? 0);
      }, 0),
    [pagedMandates, mandatePaymentSummary]
  );

  const pageMandateRemaining = useMemo(
    () =>
      pagedMandates.reduce((sum, m) => {
        const summary = mandatePaymentSummary[m.id];
        const remaining = summary
          ? summary.remaining
          : Number(m.totalAmount ?? m.total_amount ?? 0);
        return sum + Number(remaining);
      }, 0),
    [pagedMandates, mandatePaymentSummary]
  );

  const pagePaymentAmount = useMemo(
    () => pagedPayments.reduce((sum, p) => sum + Number(p.amount ?? 0), 0),
    [pagedPayments]
  );

  const mandateStartIndex = (mandatePage - 1) * rowsPerPage;
  const paymentStartIndex = (paymentPage - 1) * rowsPerPage;

  const renderPagination = (currentPage, totalPages, onPageChange, totalRows) => {
    if (totalRows === 0) return null;

    const pageButtons = [];
    const windowSize = 5;
    const half = Math.floor(windowSize / 2);
    let start = Math.max(1, currentPage - half);
    let end = Math.min(totalPages, start + windowSize - 1);
    start = Math.max(1, end - windowSize + 1);

    for (let i = start; i <= end; i += 1) {
      pageButtons.push(i);
    }

    return (
      <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-t border-gray-200 dark:border-gray-700 bg-gray-50 dark:bg-gray-900/50">
        <div className="text-xs md:text-sm text-gray-600 dark:text-gray-300">
          Page {currentPage} of {totalPages} ({totalRows} records)
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => onPageChange(1)}
            disabled={currentPage <= 1}
            className="px-2 py-1 text-xs md:text-sm rounded border border-gray-300 dark:border-gray-600 disabled:opacity-50 disabled:cursor-not-allowed hover:bg-white dark:hover:bg-gray-800"
          >
            First
          </button>
          <button
            type="button"
            onClick={() => onPageChange(currentPage - 1)}
            disabled={currentPage <= 1}
            className="px-2 py-1 text-xs md:text-sm rounded border border-gray-300 dark:border-gray-600 disabled:opacity-50 disabled:cursor-not-allowed hover:bg-white dark:hover:bg-gray-800"
          >
            Prev
          </button>
          {start > 1 && (
            <>
              <button
                type="button"
                onClick={() => onPageChange(1)}
                className="px-2 py-1 text-xs md:text-sm rounded border border-gray-300 dark:border-gray-600 hover:bg-white dark:hover:bg-gray-800"
              >
                1
              </button>
              {start > 2 && <span className="px-1 text-xs text-gray-500">...</span>}
            </>
          )}
          {pageButtons.map((pageNo) => (
            <button
              key={pageNo}
              type="button"
              onClick={() => onPageChange(pageNo)}
              className={`px-2 py-1 text-xs md:text-sm rounded border ${
                currentPage === pageNo
                  ? 'bg-indigo-600 border-indigo-600 text-white'
                  : 'border-gray-300 dark:border-gray-600 hover:bg-white dark:hover:bg-gray-800'
              }`}
              aria-current={currentPage === pageNo ? 'page' : undefined}
            >
              {pageNo}
            </button>
          ))}
          {end < totalPages && (
            <>
              {end < totalPages - 1 && <span className="px-1 text-xs text-gray-500">...</span>}
              <button
                type="button"
                onClick={() => onPageChange(totalPages)}
                className="px-2 py-1 text-xs md:text-sm rounded border border-gray-300 dark:border-gray-600 hover:bg-white dark:hover:bg-gray-800"
              >
                {totalPages}
              </button>
            </>
          )}
          <button
            type="button"
            onClick={() => onPageChange(currentPage + 1)}
            disabled={currentPage >= totalPages}
            className="px-2 py-1 text-xs md:text-sm rounded border border-gray-300 dark:border-gray-600 disabled:opacity-50 disabled:cursor-not-allowed hover:bg-white dark:hover:bg-gray-800"
          >
            Next
          </button>
          <button
            type="button"
            onClick={() => onPageChange(totalPages)}
            disabled={currentPage >= totalPages}
            className="px-2 py-1 text-xs md:text-sm rounded border border-gray-300 dark:border-gray-600 disabled:opacity-50 disabled:cursor-not-allowed hover:bg-white dark:hover:bg-gray-800"
          >
            Last
          </button>
        </div>
      </div>
    );
  };

  const getStatusClass = (status) => {
    const classes = {
      Active: 'bg-green-100 text-green-700',
      'Waiting Approval': 'bg-yellow-100 text-yellow-700',
  Rejected: 'bg-red-100 text-red-700',
  Cancelled: 'bg-gray-100 text-gray-700',
  'Fully Paid': 'bg-emerald-100 text-emerald-700',
      Successful: 'bg-green-100 text-green-700',
      'Insufficient Amount': 'bg-yellow-100 text-yellow-700',
      Failed: 'bg-red-100 text-red-700',
    };
    return classes[status] || 'bg-gray-100 text-gray-700';
  };

  const escapeCsv = (value) => {
    const raw = value == null ? '' : String(value);
    const escaped = raw.replace(/"/g, '""');
    return `"${escaped}"`;
  };

  const getReportExportData = () => {
    const today = new Date().toISOString().slice(0, 10);

    if (reportMode === 'payments') {
      const headers = ['S/N', 'Customer', 'Check Number', 'Branch', 'Amount', 'Date', 'Status'];
      const rows = filteredPayments.map((payment, index) => [
        index + 1,
        payment.customer_name || payment.customerName || 'Customer',
        payment.check_number || payment.checkNumber || '',
        payment.branchName || payment.branch_name || payment.branch || '',
        Number(payment.amount ?? 0),
        normalizeDateOnly(payment.payment_date || payment.paymentDate || payment.date),
        payment.status || '',
      ]);

      rows.push(['', '', '', 'TOTAL PAYMENTS', Number(totalPaymentAmount), '', `Count: ${filteredPayments.length}`]);

      return {
        fileBaseName: `payments-report-${today}`,
        title: 'Payments Report',
        headers,
        rows,
      };
    }

    const headers = [
      'S/N',
      'Customer',
      'Check Number',
      'Branch',
      'Installment',
      'Total Amount',
      'Paid Amount',
      'Balance',
      'Frequency',
      'Created At',
      'Status',
    ];

    const rows = filteredMandates.map((mandate, index) => {
      const createdAt = normalizeDateOnly(mandate.created_at || mandate.createdAt || mandate.start_date || mandate.startDate);
      const summary = mandatePaymentSummary[mandate.id] || { paid: 0, remaining: 0 };
      return [
        index + 1,
        mandate.customer_name || mandate.customerName || '',
        mandate.check_number || mandate.checkNumber || '',
        mandate.branchName || mandate.branch_name || mandate.branch || '',
        Number(mandate.installmentAmount ?? mandate.installment_amount ?? 0),
        Number(mandate.totalAmount ?? mandate.total_amount ?? 0),
        Number(summary.paid ?? 0),
        Number(summary.remaining ?? 0),
        `${mandate.frequency || ''} ${(mandate.frequencyType || mandate.frequency_type || '').toUpperCase()}`.trim(),
        createdAt,
        mandate.status || '',
      ];
    });

    rows.push([
      '',
      '',
      '',
      'TOTAL MANDATES',
      Number(totalMandateInstallment),
      Number(totalMandateTotal),
      Number(totalMandatePaid),
      Number(totalMandateRemaining),
      '',
      '',
      `Count: ${filteredMandates.length}`,
    ]);

    return {
      fileBaseName: `mandates-report-${today}`,
      title: 'Mandates Report',
      headers,
      rows,
    };
  };

  const downloadBlobFile = (blob, filename) => {
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  };

  const downloadCurrentReport = async (format) => {
    const { fileBaseName, title, headers, rows } = getReportExportData();

    if (format === 'csv') {
      const csv = [headers, ...rows].map((row) => row.map(escapeCsv).join(',')).join('\n');
      const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
      downloadBlobFile(blob, `${fileBaseName}.csv`);
      return;
    }

    if (format === 'excel') {
      const ExcelJS = (await import('exceljs')).default;
      const workbook = new ExcelJS.Workbook();
      const worksheet = workbook.addWorksheet('Report');
      worksheet.addRow(headers);
      rows.forEach((row) => worksheet.addRow(row));

      worksheet.columns.forEach((column) => {
        let maxLength = 12;
        column.eachCell({ includeEmpty: true }, (cell) => {
          const len = String(cell.value ?? '').length;
          if (len > maxLength) maxLength = len;
        });
        column.width = Math.min(maxLength + 2, 40);
      });

      const headerRow = worksheet.getRow(1);
      headerRow.font = { bold: true, color: { argb: 'FFFFFFFF' } };
      headerRow.fill = {
        type: 'pattern',
        pattern: 'solid',
        fgColor: { argb: '4F46E5' },
      };

      const buffer = await workbook.xlsx.writeBuffer();
      const blob = new Blob([
        buffer,
      ], {
        type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      });
      downloadBlobFile(blob, `${fileBaseName}.xlsx`);
      return;
    }

    if (format === 'pdf') {
      const { jsPDF } = await import('jspdf');
      const { default: autoTable } = await import('jspdf-autotable');
      const doc = new jsPDF({ orientation: 'landscape', unit: 'pt', format: 'a4' });
      doc.setFontSize(12);
      doc.text(title, 40, 36);
      autoTable(doc, {
        head: [headers],
        body: rows,
        startY: 48,
        styles: { fontSize: 8, cellPadding: 4 },
        headStyles: { fillColor: [79, 70, 229] },
        margin: { left: 20, right: 20 },
      });
      doc.save(`${fileBaseName}.pdf`);
    }
  };

  return (
    <div className="space-y-6 print-office-reports">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">
            {reportMode === 'payments' ? 'Payments Report' : 'Mandates Report'}
          </h1>
          <p className="text-gray-600 dark:text-gray-400 mt-1">
            {reportMode === 'payments'
              ? 'View back-office payment performance.'
              : 'View back-office mandate performance.'}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => downloadCurrentReport('pdf')}
            className="text-xs md:text-sm px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Download PDF
          </button>
          <button
            type="button"
            onClick={() => downloadCurrentReport('excel')}
            className="text-xs md:text-sm px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Download Excel
          </button>
          <button
            type="button"
            onClick={() => downloadCurrentReport('csv')}
            className="text-xs md:text-sm px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Download CSV
          </button>
          <button
            type="button"
            onClick={loadReportsData}
            className="text-xs md:text-sm px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Reload
          </button>
          <button
            type="button"
            onClick={() => window.print()}
            className="text-xs md:text-sm px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700"
          >
            Print
          </button>
        </div>
      </div>

      {/* Date range selector */}
      <form className="flex flex-wrap items-end gap-4 bg-white dark:bg-gray-800 rounded-lg shadow px-4 py-3">
        <div>
          <label
            htmlFor="reports_from_date"
            className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1"
          >
            From date
          </label>
          <input
            id="reports_from_date"
            name="fromDate"
            type="date"
            value={fromDate}
            onChange={(e) => setFromDate(e.target.value)}
            className="px-3 py-2 text-sm border rounded-lg dark:bg-gray-700 dark:border-gray-600"
          />
        </div>
        <div>
          <label
            htmlFor="reports_to_date"
            className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1"
          >
            To date
          </label>
          <input
            id="reports_to_date"
            name="toDate"
            type="date"
            value={toDate}
            onChange={(e) => setToDate(e.target.value)}
            className="px-3 py-2 text-sm border rounded-lg dark:bg-gray-700 dark:border-gray-600"
          />
        </div>
        <div>
          <label
            htmlFor="reports_branch_filter"
            className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1"
          >
            Branch
          </label>
          {userHasAllBranches || userBranchIds.length > 0 ? (
            <select
              id="reports_branch_filter"
              name="reports_branch_filter"
              value={branchFilter}
              onChange={(e) => setBranchFilter(e.target.value)}
              className="px-3 py-2 text-sm border rounded-lg dark:bg-gray-700 dark:border-gray-600"
            >
              <option value="all">All branches</option>
              {branchOptions.map((b) => (
                <option key={b} value={b}>
                  {b}
                </option>
              ))}
            </select>
          ) : (
            <div className="px-3 py-2 text-sm border rounded-lg dark:bg-gray-700 dark:border-gray-600 bg-gray-50">
              {userBranchName || 'Branch-restricted user'}
            </div>
          )}
        </div>
        <div className="flex-1 min-w-40">
          <label
            htmlFor="reports_search"
            className="block text-xs font-semibold text-gray-600 dark:text-gray-300 mb-1"
          >
            Search (customer, check, branch)
          </label>
          <input
            id="reports_search"
            name="searchTerm"
            type="text"
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            autoComplete="off"
            spellCheck="false"
            onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
            className="w-full px-3 py-2 text-sm border rounded-lg dark:bg-gray-700 dark:border-gray-600"
            placeholder={
              reportMode === 'payments'
                ? 'Type to filter payments'
                : 'Type to filter mandates'
            }
          />
        </div>
        <button
          type="button"
          onClick={() => {
            setFromDate('');
            setToDate('');
            setBranchFilter('all');
            setSearchTerm('');
            if (reportMode === 'payments') {
              setPaymentFilter('all');
              setPaymentPage(1);
            } else {
              setMandateFilter('all');
              setMandatePage(1);
            }
          }}
          className="ml-auto text-xs px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-600 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700"
        >
          Clear filters
        </button>
      </form>

      {reportMode === 'mandates' && (
        <>
          <div className="flex flex-wrap items-center gap-3 mb-3">
            <span className="text-sm font-medium text-gray-700 dark:text-gray-200">Status</span>
            <div className="flex flex-wrap gap-2">
              {mandateStatusTabs.map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  onClick={() => {
                    setMandateFilter(tab.key);
                    setMandatePage(1);
                  }}
                  className={`text-xs md:text-sm px-3 py-1.5 rounded-full border transition ${
                    mandateFilter === tab.key
                      ? 'bg-indigo-600 border-indigo-600 text-white'
                      : 'bg-white dark:bg-gray-900 border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-800'
                  }`}
                >
                  {tab.label}
                </button>
              ))}
            </div>
            <div className="ml-auto flex items-center gap-2">
              <label htmlFor="mandates_rows_per_page" className="text-xs font-semibold text-gray-600 dark:text-gray-300">
                Rows
              </label>
              <select
                id="mandates_rows_per_page"
                value={rowsPerPage}
                onChange={(e) => {
                  setRowsPerPage(Number(e.target.value));
                  setMandatePage(1);
                }}
                className="text-xs px-2 py-1 rounded border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900"
              >
                <option value={10}>10</option>
                <option value={20}>20</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
              </select>
            </div>
          </div>
          <div className="bg-white dark:bg-gray-800 rounded-lg shadow overflow-x-auto">
            <table className="w-full min-w-225">
              <thead className="bg-gray-50 dark:bg-gray-700">
                <tr>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    S/N
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Customer
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Check Number
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Branch
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Installment
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Total Amount
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Paid Amount
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Balance
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Frequency
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Created At
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Status
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-200 dark:divide-gray-700">
                {pagedMandates.map((mandate, index) => {
                  // Format created_at as yyyy-MM-dd
                  const createdAt = normalizeDateOnly(mandate.created_at || mandate.createdAt || mandate.start_date || mandate.startDate);
                  return (
                    <tr key={mandate.id}>
                      <td className="px-6 py-4 text-sm">{mandateStartIndex + index + 1}</td>
                      <td className="px-6 py-4 text-sm">
                        {mandate.customer_name || mandate.customerName || ''}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        {mandate.check_number || mandate.checkNumber || ''}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        {mandate.branchName || mandate.branch_name || mandate.branch || ''}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        TZS {Number(mandate.installmentAmount ?? mandate.installment_amount ?? 0).toLocaleString()}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        TZS {Number(mandate.totalAmount ?? mandate.total_amount ?? 0).toLocaleString()}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        {(() => {
                          const summary = mandatePaymentSummary[mandate.id];
                          const paid = summary ? summary.paid : 0;
                          return `TZS ${Number(paid).toLocaleString()}`;
                        })()}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        {(() => {
                          const summary = mandatePaymentSummary[mandate.id];
                          const remaining = summary ? summary.remaining : Number(mandate.totalAmount ?? mandate.total_amount ?? 0);
                          return `TZS ${Number(remaining).toLocaleString()}`;
                        })()}
                      </td>
                      <td className="px-6 py-4 text-sm">
                        {mandate.frequency}{' '}
                        {(mandate.frequencyType || mandate.frequency_type || '').toUpperCase()}
                      </td>
                      <td className="px-6 py-4 text-sm">{createdAt}</td>
                      <td className="px-6 py-4">
                        <span
                          className={`px-3 py-1 rounded-full text-xs font-semibold ${getStatusClass(
                            mandate.status
                          )}`}
                        >
                          {mandate.status}
                        </span>
                      </td>
                    </tr>
                  );
                })}
                {filteredMandates.length > 0 && (
                  <>
                  <tr className="bg-gray-50 dark:bg-gray-900">
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      Page totals: {pagedMandates.length}
                    </td>
                    <td className="px-6 py-3" colSpan={3} />
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {pageMandateInstallment.toLocaleString()}
                    </td>
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {pageMandateTotal.toLocaleString()}
                    </td>
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {pageMandatePaid.toLocaleString()}
                    </td>
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {pageMandateRemaining.toLocaleString()}
                    </td>
                    <td className="px-6 py-3" colSpan={2} />
                  </tr>
                  <tr className="bg-indigo-50 dark:bg-indigo-950/30">
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      Filtered totals: {filteredMandates.length}
                    </td>
                    <td className="px-6 py-3" colSpan={3} />
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {totalMandateInstallment.toLocaleString()}
                    </td>
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {totalMandateTotal.toLocaleString()}
                    </td>
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {totalMandatePaid.toLocaleString()}
                    </td>
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {totalMandateRemaining.toLocaleString()}
                    </td>
                    <td className="px-6 py-3" colSpan={2} />
                  </tr>
                  </>
                )}
              </tbody>
            </table>
            {renderPagination(mandatePage, mandateTotalPages, setMandatePage, filteredMandates.length)}
          </div>
        </>
      )}

      {reportMode === 'payments' && (
        <>
          <div className="flex flex-wrap items-center gap-3 mb-3">
            <span className="text-sm font-medium text-gray-700 dark:text-gray-200">Status</span>
            <div className="flex flex-wrap gap-2">
              {paymentStatusTabs.map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  onClick={() => {
                    setPaymentFilter(tab.key);
                    setPaymentPage(1);
                  }}
                  className={`text-xs md:text-sm px-3 py-1.5 rounded-full border transition ${
                    paymentFilter === tab.key
                      ? 'bg-indigo-600 border-indigo-600 text-white'
                      : 'bg-white dark:bg-gray-900 border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-800'
                  }`}
                >
                  {tab.label}
                </button>
              ))}
            </div>
            <div className="ml-auto flex items-center gap-2">
              <label htmlFor="payments_rows_per_page" className="text-xs font-semibold text-gray-600 dark:text-gray-300">
                Rows
              </label>
              <select
                id="payments_rows_per_page"
                value={rowsPerPage}
                onChange={(e) => {
                  setRowsPerPage(Number(e.target.value));
                  setPaymentPage(1);
                }}
                className="text-xs px-2 py-1 rounded border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900"
              >
                <option value={10}>10</option>
                <option value={20}>20</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
              </select>
            </div>
          </div>
          <div className="bg-white dark:bg-gray-800 rounded-lg shadow overflow-x-auto">
            <table className="w-full min-w-225">
              <thead className="bg-gray-50 dark:bg-gray-700">
                <tr>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    S/N
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Customer
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Check Number
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Branch
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Amount
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Date
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium text-gray-500 dark:text-gray-300 uppercase">
                    Status
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-200 dark:divide-gray-700">
                {pagedPayments.map((payment, index) => (
                  <tr key={payment.id}>
                    <td className="px-6 py-4 text-sm">{paymentStartIndex + index + 1}</td>
                    <td className="px-6 py-4 text-sm">
                      {payment.customer_name || payment.customerName || 'Customer'}
                    </td>
                    <td className="px-6 py-4 text-sm">
                      {payment.check_number || payment.checkNumber || ''}
                    </td>
                    <td className="px-6 py-4 text-sm">
                      {payment.branchName || payment.branch_name || payment.branch || ''}
                    </td>
                    <td className="px-6 py-4 text-sm">TZS {Number(payment.amount ?? 0).toLocaleString()}</td>
                    <td className="px-6 py-4 text-sm">{normalizeDateOnly(payment.payment_date || payment.paymentDate || payment.date)}</td>
                    <td className="px-6 py-4">
                      <span
                        className={`px-3 py-1 rounded-full text-xs font-semibold ${getStatusClass(
                          payment.status
                        )}`}
                      >
                        {payment.status}
                      </span>
                    </td>
                  </tr>
                ))}
                {filteredPayments.length > 0 && (
                  <>
                  <tr className="bg-gray-50 dark:bg-gray-900">
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      Page totals: {pagedPayments.length}
                    </td>
                    <td className="px-6 py-3" colSpan={3} />
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {pagePaymentAmount.toLocaleString()}
                    </td>
                    <td className="px-6 py-3" colSpan={2} />
                  </tr>
                  <tr className="bg-indigo-50 dark:bg-indigo-950/30">
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      Filtered totals: {filteredPayments.length}
                    </td>
                    <td className="px-6 py-3" colSpan={3} />
                    <td className="px-6 py-3 text-xs font-semibold text-gray-700 dark:text-gray-200">
                      TZS {totalPaymentAmount.toLocaleString()}
                    </td>
                    <td className="px-6 py-3" colSpan={2} />
                  </tr>
                  </>
                )}
              </tbody>
            </table>
            {renderPagination(paymentPage, paymentTotalPages, setPaymentPage, filteredPayments.length)}
          </div>
        </>
      )}
    </div>
  );
}
