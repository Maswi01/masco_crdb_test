import React from 'react';
import { Building2, Home, User, CreditCard, FileText, Users, Settings, LogOut, Server, Activity, TerminalSquare, Shield, BookOpen } from 'lucide-react';
import { useApp } from '../context/AppContext';
import logo from '../assets/masco_logo.png';

export function Sidebar({ currentPage, setCurrentPage, onLogout, sidebarOpen, setSidebarOpen }) {
  const { user, hasPermission, hasAnyPermission } = useApp();
  const canViewDashboard = hasPermission('dashboard.read');
  const canViewCustomers = hasAnyPermission(['customers.read', 'customers.create', 'customers.update']);
  const canRequestDebit = hasPermission('mandates.create');
  const canLiquidateMandate = hasPermission('mandates.liquidate');
  const canRestructureMandate = hasPermission('mandates.restructure');
  const canLookupMandateStatus = hasPermission('mandates.status');
  const canViewReports = hasPermission('reports.read');
  const canManageUsers = hasPermission('users.manage');
  const canManageRoles = hasPermission('roles.manage');
  const canViewBranches = canManageUsers || canManageRoles;
  const canViewSystem = hasPermission('system.read');
  const canViewSettings = hasPermission('settings.read');
  const itemClasses = (key) =>
    `w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm ${
      currentPage === key
        ? 'bg-indigo-600 text-white'
        : 'text-gray-700 dark:text-gray-200 hover:bg-gray-100 dark:hover:bg-gray-800'
    }`;

  const reportSubItemClasses = (reportKey) => {
    const isActive =
      (reportKey === 'customers' && currentPage === 'customerReports') ||
      (reportKey === 'mandates' && currentPage === 'mandateReports') ||
      (reportKey === 'payments' && currentPage === 'paymentReports') ||
      (reportKey === 'monthlyCollection' && currentPage === 'monthlyCollectionReport') ||
      (reportKey === 'collectionExceptions' && currentPage === 'collectionExceptions') ||
      (reportKey === 'periodCollection' && currentPage === 'periodCollection');

    return `w-full flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs ${
      isActive
        ? 'bg-indigo-100 text-indigo-800 dark:bg-indigo-900/40 dark:text-indigo-200'
        : 'text-gray-600 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-800'
    }`;
  };

  const officeReportsIsActive =
    currentPage === 'mandateReports' ||
    currentPage === 'paymentReports' ||
    currentPage === 'customerReports' ||
    currentPage === 'monthlyCollectionReport' ||
    currentPage === 'collectionExceptions' ||
    currentPage === 'periodCollection';
  const officeReportsLabelClasses = `w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm font-semibold ${
    officeReportsIsActive
      ? 'text-indigo-700 dark:text-indigo-300 bg-indigo-50 dark:bg-indigo-900/20'
      : 'text-gray-700 dark:text-gray-200 bg-gray-50 dark:bg-gray-800/60'
  }`;

  return (
    <>
      {/* Desktop sidebar */}
      <div className="w-64 shrink-0 bg-white dark:bg-gray-900 border-r border-gray-200 dark:border-gray-800 p-4 hidden md:flex flex-col">
        <div className="flex items-center gap-2 mb-6">
          <img src={logo} alt="Masco Finance" className="h-10 w-auto" />
          <span className="font-bold text-lg text-gray-900 dark:text-gray-100">MASCO FINANCE</span>
        </div>
        <nav className="space-y-1 flex-1 overflow-y-auto" aria-label="Main navigation">
          {canViewDashboard && (
            <button
            id="nav_dashboard"
            name="nav_dashboard"
            type="button"
            onClick={() => setCurrentPage('dashboard')}
            className={itemClasses('dashboard')}
          >
            <Home className="w-4 h-4" /> Dashboard
          </button>
          )}
          {canViewCustomers && (
            <button
            id="nav_customers"
            name="nav_customers"
            type="button"
            onClick={() => setCurrentPage('customerList')}
            className={itemClasses('customerList')}
          >
            <Users className="w-4 h-4" /> Customers
          </button>
          )}
        {canRequestDebit && (
          <button
          id="nav_request_debit"
          name="nav_request_debit"
          type="button"
          onClick={() => setCurrentPage('request')}
          className={itemClasses('request')}
        >
          <CreditCard className="w-4 h-4" /> Request Debit
        </button>
        )}
        {canLiquidateMandate && (
          <button
            id="nav_liquidate"
            name="nav_liquidate"
            type="button"
            onClick={() => setCurrentPage('liquidate')}
            className={itemClasses('liquidate')}
          >
            <FileText className="w-4 h-4" /> Liquidate Mandate
          </button>
        )}
        {canRestructureMandate && (
          <button
            id="nav_restructure"
            name="nav_restructure"
            type="button"
            onClick={() => setCurrentPage('restructure')}
            className={itemClasses('restructure')}
          >
            <CreditCard className="w-4 h-4" /> Restructure Mandate
          </button>
        )}
        {canLookupMandateStatus && (
          <button
            id="nav_mandate_status"
            name="nav_mandate_status"
            type="button"
            onClick={() => setCurrentPage('mandateStatus')}
            className={itemClasses('mandateStatus')}
          >
            <Activity className="w-4 h-4" /> Mandate Status
          </button>
        )}
        {canViewReports && (
          <div className="space-y-1 pt-1">
            <div
              id="nav_office_reports"
              name="nav_office_reports"
              className={officeReportsLabelClasses}
            >
              <FileText className="w-4 h-4" /> Office Reports
            </div>
            <div className="pl-4 space-y-1">
              <button
                id="nav_reports_customers"
                name="nav_reports_customers"
                type="button"
                onClick={() => setCurrentPage('customerReports')}
                className={reportSubItemClasses('customers')}
              >
                Customers
              </button>
              <button
                id="nav_reports_mandates"
                name="nav_reports_mandates"
                type="button"
                onClick={() => setCurrentPage('mandateReports')}
                className={reportSubItemClasses('mandates')}
              >
                Mandates
              </button>
              <button
                id="nav_reports_payments"
                name="nav_reports_payments"
                type="button"
                onClick={() => setCurrentPage('paymentReports')}
                className={reportSubItemClasses('payments')}
              >
                Payments
              </button>
              <button
                id="nav_reports_monthly_collection"
                name="nav_reports_monthly_collection"
                type="button"
                onClick={() => setCurrentPage('monthlyCollectionReport')}
                className={reportSubItemClasses('monthlyCollection')}
              >
                Monthly Collection
              </button>
              <button type="button" onClick={() => setCurrentPage('collectionExceptions')} className={reportSubItemClasses('collectionExceptions')}>
                Collection Exceptions
              </button>
              <button type="button" onClick={() => setCurrentPage('periodCollection')} className={reportSubItemClasses('periodCollection')}>
                Period Collection
              </button>
            </div>
          </div>
        )}
      {canManageUsers && (
				<button
          id="nav_users"
          name="nav_users"
          type="button"
          onClick={() => setCurrentPage('users')}
          className={itemClasses('users')}
        >
          <Users className="w-4 h-4" /> Users
        </button>
			)}
        {canManageRoles && (
          <button
            id="nav_roles"
            name="nav_roles"
            type="button"
            onClick={() => setCurrentPage('roles')}
            className={itemClasses('roles')}
          >
            <Shield className="w-4 h-4" /> Roles & Permissions
          </button>
        )}
  				{canViewBranches && (
            <button
              id="nav_branches"
              name="nav_branches"
              type="button"
              onClick={() => setCurrentPage('branches')}
              className={itemClasses('branches')}
            >
              <Building2 className="w-4 h-4" /> Branches
            </button>
            )}
            {canViewSystem && (
            <>
              <button
                id="nav_system_panel"
                name="nav_system_panel"
                type="button"
                onClick={() => setCurrentPage('systemPanel')}
                className={itemClasses('systemPanel')}
              >
                <Server className="w-4 h-4" /> System Status
              </button>
              <button
                id="nav_crdb_requests"
                name="nav_crdb_requests"
                type="button"
                onClick={() => setCurrentPage('crdbRequestsLog')}
                className={itemClasses('crdbRequestsLog')}
              >
                <Activity className="w-4 h-4" /> CRDB Requests Log
              </button>
              <button
                id="nav_callback_audit"
                name="nav_callback_audit"
                type="button"
                onClick={() => setCurrentPage('callbackAuditLog')}
                className={itemClasses('callbackAuditLog')}
              >
                <FileText className="w-4 h-4" /> Callback Audit Log
              </button>
              <button
                id="nav_audit_log"
                name="nav_audit_log"
                type="button"
                onClick={() => setCurrentPage('auditLog')}
                className={itemClasses('auditLog')}
              >
                <Shield className="w-4 h-4" /> Audit Log
              </button>
              <button
                id="nav_ipsec_tunnels"
                name="nav_ipsec_tunnels"
                type="button"
                onClick={() => setCurrentPage('ipsecTunnels')}
                className={itemClasses('ipsecTunnels')}
              >
                <Activity className="w-4 h-4" /> IPSec Tunnels
              </button>
              <button
                id="nav_server_terminal"
                name="nav_server_terminal"
                type="button"
                onClick={() => setCurrentPage('serverTerminal')}
                className={itemClasses('serverTerminal')}
              >
                <TerminalSquare className="w-4 h-4" /> Server Terminal
              </button>
            </>
          )}
  				{canViewSettings && (
            <button
              id="nav_settings"
              name="nav_settings"
              type="button"
              onClick={() => setCurrentPage('settings')}
              className={itemClasses('settings')}
            >
              <Settings className="w-4 h-4" /> Settings
            </button>
          )}
          {canViewSystem && (
          <button
            id="nav_api_docs"
            name="nav_api_docs"
            type="button"
            onClick={() => setCurrentPage('apiDocs')}
            className={itemClasses('apiDocs')}
            title="API Documentation - Requires system.read permission"
          >
            <BookOpen className="w-4 h-4" /> API Docs
          </button>
        )}
      </nav>
      <button
        onClick={onLogout}
        className="mt-4 flex items-center gap-2 text-sm text-red-600 hover:text-red-700"
      >
        <LogOut className="w-4 h-4" /> Logout
      </button>
      </div>

      {/* Mobile sidebar overlay */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 z-40 flex md:hidden"
          role="dialog"
          aria-modal="true"
        >
          <div
            className="fixed inset-0 bg-black/40"
            onClick={() => setSidebarOpen(false)}
          />
          <div className="relative z-50 w-64 max-w-full h-full bg-white dark:bg-gray-900 border-r border-gray-200 dark:border-gray-800 p-4 flex flex-col">
            <div className="flex items-center justify-between gap-2 mb-8">
              <div className="flex items-center gap-3">
                <img src={logo} alt="Masco Finance" className="h-10 w-auto" />
                <span className="font-bold text-lg text-gray-900 dark:text-gray-100">MASCO FINANCE</span>
              </div>
              <button
                type="button"
                className="text-gray-500 hover:text-gray-900 dark:text-gray-300 dark:hover:text-white"
                onClick={() => setSidebarOpen(false)}
              >
                <span className="sr-only">Close menu</span>
                &times;
              </button>
            </div>
            <nav className="space-y-1 flex-1 overflow-y-auto" aria-label="Main navigation">
              {canViewDashboard && (
                <button
                  id="nav_dashboard_mobile"
                  name="nav_dashboard_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('dashboard');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('dashboard')}
                >
                  <Home className="w-4 h-4" /> Dashboard
                </button>
              )}
              {canViewCustomers && (
                <button
                  id="nav_customers_mobile"
                  name="nav_customers_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('customerList');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('customerList')}
                >
                  <Users className="w-4 h-4" /> Customers
                </button>
              )}
              {canRequestDebit && (
                <button
                  id="nav_request_debit_mobile"
                  name="nav_request_debit_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('request');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('request')}
                >
                  <CreditCard className="w-4 h-4" /> Request Debit
                </button>
              )}
              {canLiquidateMandate && (
                <button
                  id="nav_liquidate_mobile"
                  name="nav_liquidate_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('liquidate');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('liquidate')}
                >
                  <FileText className="w-4 h-4" /> Liquidate Mandate
                </button>
              )}
              {canRestructureMandate && (
                <button
                  id="nav_restructure_mobile"
                  name="nav_restructure_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('restructure');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('restructure')}
                >
                  <CreditCard className="w-4 h-4" /> Restructure Mandate
                </button>
              )}
              {canLookupMandateStatus && (
                <button
                  id="nav_mandate_status_mobile"
                  name="nav_mandate_status_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('mandateStatus');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('mandateStatus')}
                >
                  <Activity className="w-4 h-4" /> Mandate Status
                </button>
              )}
              {canViewReports && (
                <div className="space-y-1">
                  <div
                    id="nav_office_reports_mobile"
                    name="nav_office_reports_mobile"
                    className={officeReportsLabelClasses}
                  >
                    <FileText className="w-4 h-4" /> Office Reports
                  </div>
                  <div className="pl-4 space-y-1">
                    <button
                      id="nav_reports_customers_mobile"
                      name="nav_reports_customers_mobile"
                      type="button"
                      onClick={() => {
                        setCurrentPage('customerReports');
                        setSidebarOpen(false);
                      }}
                      className={reportSubItemClasses('customers')}
                    >
                      Customers
                    </button>
                    <button
                      id="nav_reports_mandates_mobile"
                      name="nav_reports_mandates_mobile"
                      type="button"
                      onClick={() => {
                        setCurrentPage('mandateReports');
                        setSidebarOpen(false);
                      }}
                      className={reportSubItemClasses('mandates')}
                    >
                      Mandates
                    </button>
                    <button
                      id="nav_reports_payments_mobile"
                      name="nav_reports_payments_mobile"
                      type="button"
                      onClick={() => {
                        setCurrentPage('paymentReports');
                        setSidebarOpen(false);
                      }}
                      className={reportSubItemClasses('payments')}
                    >
                      Payments
                    </button>
                    <button
                      id="nav_reports_monthly_collection_mobile"
                      name="nav_reports_monthly_collection_mobile"
                      type="button"
                      onClick={() => {
                        setCurrentPage('monthlyCollectionReport');
                        setSidebarOpen(false);
                      }}
                      className={reportSubItemClasses('monthlyCollection')}
                    >
                      Monthly Collection
                    </button>
                    <button type="button" onClick={() => { setCurrentPage('collectionExceptions'); setSidebarOpen(false); }} className={reportSubItemClasses('collectionExceptions')}>
                      Collection Exceptions
                    </button>
                    <button type="button" onClick={() => { setCurrentPage('periodCollection'); setSidebarOpen(false); }} className={reportSubItemClasses('periodCollection')}>
                      Period Collection
                    </button>
                  </div>
                </div>
              )}
              {canManageUsers && (
                <button
                  id="nav_users_mobile"
                  name="nav_users_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('users');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('users')}
                >
                  <Users className="w-4 h-4" /> Users
                </button>
              )}
              {canManageRoles && (
                <button
                  id="nav_roles_mobile"
                  name="nav_roles_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('roles');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('roles')}
                >
                  <Shield className="w-4 h-4" /> Roles & Permissions
                </button>
              )}
              {canViewBranches && (
                <button
                  id="nav_branches_mobile"
                  name="nav_branches_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('branches');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('branches')}
                >
                  <Building2 className="w-4 h-4" /> Branches
                </button>
              )}
        {canViewSystem && (
          <>
            <button
              id="nav_system_panel_mobile"
              name="nav_system_panel_mobile"
              type="button"
              onClick={() => {
                setCurrentPage('systemPanel');
                setSidebarOpen(false);
              }}
              className={itemClasses('systemPanel')}
            >
              <Server className="w-4 h-4" /> System Status
            </button>
            <button
              id="nav_crdb_requests_mobile"
              name="nav_crdb_requests_mobile"
              type="button"
              onClick={() => {
                setCurrentPage('crdbRequestsLog');
                setSidebarOpen(false);
              }}
              className={itemClasses('crdbRequestsLog')}
            >
              <Activity className="w-4 h-4" /> CRDB Requests Log
            </button>
            <button
              id="nav_callback_audit_mobile"
              name="nav_callback_audit_mobile"
              type="button"
              onClick={() => {
                setCurrentPage('callbackAuditLog');
                setSidebarOpen(false);
              }}
              className={itemClasses('callbackAuditLog')}
            >
              <FileText className="w-4 h-4" /> Callback Audit Log
            </button>
            <button
              id="nav_audit_log_mobile"
              name="nav_audit_log_mobile"
              type="button"
              onClick={() => {
                setCurrentPage('auditLog');
                setSidebarOpen(false);
              }}
              className={itemClasses('auditLog')}
            >
              <Shield className="w-4 h-4" /> Audit Log
            </button>
            <button
              id="nav_ipsec_tunnels_mobile"
              name="nav_ipsec_tunnels_mobile"
              type="button"
              onClick={() => {
                setCurrentPage('ipsecTunnels');
                setSidebarOpen(false);
              }}
              className={itemClasses('ipsecTunnels')}
            >
              <Activity className="w-4 h-4" /> IPSec Tunnels
            </button>
            <button
              id="nav_server_terminal_mobile"
              name="nav_server_terminal_mobile"
              type="button"
              onClick={() => {
                setCurrentPage('serverTerminal');
                setSidebarOpen(false);
              }}
              className={itemClasses('serverTerminal')}
            >
              <TerminalSquare className="w-4 h-4" /> Server Terminal
            </button>
          </>
        )}
              {canViewSettings && (
                <button
                  id="nav_settings_mobile"
                  name="nav_settings_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('settings');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('settings')}
                >
                  <Settings className="w-4 h-4" /> Settings
                </button>
              )}
              {canViewSystem && (
                <button
                  id="nav_api_docs_mobile"
                  name="nav_api_docs_mobile"
                  type="button"
                  onClick={() => {
                    setCurrentPage('apiDocs');
                    setSidebarOpen(false);
                  }}
                  className={itemClasses('apiDocs')}
                  title="API Documentation - Requires system.read permission"
                >
                  <BookOpen className="w-4 h-4" /> API Docs
                </button>
              )}
            </nav>
            <button
              onClick={() => {
                setSidebarOpen(false);
                onLogout();
              }}
              className="mt-4 flex items-center gap-2 text-sm text-red-600 hover:text-red-700"
            >
              <LogOut className="w-4 h-4" /> Logout
            </button>
          </div>
        </div>
      )}
    </>
  );
}
