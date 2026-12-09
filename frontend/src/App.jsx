import React, { useEffect, useState } from 'react';
import { Menu } from 'lucide-react';
import { AppContext, createPermissionHelpers } from './context/AppContext';
import { PAGE_TO_PATH } from './navigation';
import { apiLogout } from './api';
import { Sidebar } from './components/Sidebar';
import { Login } from './components/Login';
import { Dashboard } from './components/Dashboard';
import { RequestDirectDebit } from './components/RequestDirectDebit';
import { RegisterCustomer } from './components/RegisterCustomer';
import { BranchList } from './components/BranchList';
import { RegisterBranch } from './components/RegisterBranch';
import { Reports } from './components/Reports';
import { CustomerReports } from './components/CustomerReports';
import { MonthlyCollectionReport } from './components/MonthlyCollectionReport';
import { CollectionReports } from './components/CollectionReports';
import { LiquidateMandate } from './components/LiquidateMandate';
import { RestructureMandate } from './components/RestructureMandate';
import { MandateStatus } from './components/MandateStatus';
import { UsersManagement } from './components/UsersManagement';
import { SettingsPage } from './components/SettingsPage';
import { SystemPanel } from './components/SystemPanel';
import { IpsecTunnels } from './components/IpsecTunnels';
import { IpsecTunnelConfig } from './components/IpsecTunnelConfig';
import { ServerTerminal } from './components/ServerTerminal';
import { UserRegistration } from './components/UserRegistration';
import { CustomerList } from './components/CustomerList';
import { ApiDocs } from './pages/ApiDocs';

import CallbackAuditLog from './components/CallbackAuditLog';
import CrdbRequestsLog from './components/CrdbRequestsLog';
import RolesList from './components/RolesList';
import AuditLog from './components/AuditLog';

export default function App({ initialPage = 'dashboard' }) {
  const [authToken, setAuthToken] = useState(() => localStorage.getItem('authToken') || '');
  const [user, setUser] = useState(() => {
    const stored = localStorage.getItem('authUser');
    try {
      return stored ? JSON.parse(stored) : null;
    } catch (_e) {
      return null;
    }
  });
  const [isAuthenticated, setIsAuthenticated] = useState(() => !!localStorage.getItem('authToken'));
  const [currentPage, setCurrentPage] = useState(initialPage);
  const [pageParams, setPageParams] = useState(() => {
    const raw = sessionStorage.getItem('pendingPageParams');
    if (!raw) return null;
    try {
      const parsed = JSON.parse(raw);
      if (parsed?.page === initialPage) {
        sessionStorage.removeItem('pendingPageParams');
        return parsed.params || null;
      }
    } catch (_err) {
      // Ignore malformed storage data.
    }
    return null;
  });
  const [theme, setTheme] = useState('light');
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [uiState, setUiState] = useState(() => ({
    users: { search: '', page: 1, pageSize: 20 },
    customers: { search: '', page: 1, pageSize: 20 },
  }));

  const SESSION_IDLE_TIMEOUT = 15 * 60 * 1000; // 15 minutes in milliseconds

  const toggleTheme = () => setTheme(prev => prev === 'light' ? 'dark' : 'light');
  const getViewState = (view) => uiState[view] || {};
  const updateViewState = (view, partial) => {
    setUiState((prev) => ({ ...prev, [view]: { ...(prev[view] || {}), ...partial } }));
  };
  const handleLogin = (userData) => {
    // userData now includes: token, email, first_name, last_name, branch_id, branch_name, 
    // permissions (array), roles (array), branch_ids (array), has_all_branches (bool)
    setUser(userData);
    setIsAuthenticated(true);
    if (userData.token) setAuthToken(userData.token);
    navigateToPage('dashboard');
    setPageParams(null);
    // Reset idle timer on login
    resetIdleTimer();
  };
  const handleLogout = () => { 
    // Revoke the server-side session; local state is cleared regardless of the outcome.
    apiLogout(authToken);
    setIsAuthenticated(false); 
    setUser(null); 
    setAuthToken('');
    setCurrentPage(initialPage);
    setPageParams(null);
    localStorage.removeItem('authToken');
    localStorage.removeItem('authUser');
    sessionStorage.removeItem('pendingPageParams');
    clearIdleTimer();
  };
  
  const navigateToPage = (page, params = null) => {
    const targetPath = PAGE_TO_PATH[page] || PAGE_TO_PATH.dashboard;
    if (params) {
      sessionStorage.setItem('pendingPageParams', JSON.stringify({ page, params }));
    } else {
      sessionStorage.removeItem('pendingPageParams');
    }

    if (window.location.pathname !== targetPath) {
      window.location.href = targetPath;
      return;
    }

    setCurrentPage(page);
    setPageParams(params || null);
  };

  // Idle timeout management
  const idleTimerRef = React.useRef(null);
  const lastActivityRef = React.useRef(Date.now());

  const resetIdleTimer = () => {
    lastActivityRef.current = Date.now();
    
    // Clear existing timer
    if (idleTimerRef.current) {
      clearTimeout(idleTimerRef.current);
    }

    // Set new timer - logout if no activity for 15 minutes
    idleTimerRef.current = setTimeout(() => {
      handleLogout();
    }, SESSION_IDLE_TIMEOUT);
  };

  const clearIdleTimer = () => {
    if (idleTimerRef.current) {
      clearTimeout(idleTimerRef.current);
      idleTimerRef.current = null;
    }
  };

  // Track user activity (clicks, key presses) to reset idle timer
  React.useEffect(() => {
    if (!isAuthenticated) return;

    const handleActivity = () => {
      resetIdleTimer();
    };

    // Listen for user activity events
    const events = ['mousedown', 'keydown', 'scroll', 'touchstart'];
    events.forEach(event => {
      document.addEventListener(event, handleActivity, { passive: true });
    });

    // Initialize timer on mount
    resetIdleTimer();

    return () => {
      events.forEach(event => {
        document.removeEventListener(event, handleActivity);
      });
      clearIdleTimer();
    };
  }, [isAuthenticated]);

  React.useEffect(() => {
    if (authToken) localStorage.setItem('authToken', authToken);
    else localStorage.removeItem('authToken');
  }, [authToken]);

  useEffect(() => {
    setIsAuthenticated(!!authToken);
  }, [authToken]);

  useEffect(() => {
    if (user) localStorage.setItem('authUser', JSON.stringify(user));
    else localStorage.removeItem('authUser');
  }, [user]);

  if (!isAuthenticated) return <Login onLogin={handleLogin} />;

  const permissionHelpers = createPermissionHelpers(user);
  const canRequestDebit = permissionHelpers.hasPermission('mandates.create');
  const canLiquidateMandate = permissionHelpers.hasPermission('mandates.liquidate');
  const canRestructureMandate = permissionHelpers.hasPermission('mandates.restructure');
  const canLookupMandateStatus = permissionHelpers.hasPermission('mandates.status');

  return (
    <AppContext.Provider value={{ theme, toggleTheme, user, currentPage, setCurrentPage: navigateToPage, pageParams, authToken, setAuthToken, uiState, getViewState, updateViewState, ...permissionHelpers }}>
      <div className={theme === 'dark' ? 'dark' : ''}>
        <div className="flex h-screen overflow-y-hidden bg-gray-50 dark:bg-gray-900">
          <Sidebar
            currentPage={currentPage}
            setCurrentPage={navigateToPage}
            onLogout={handleLogout}
            sidebarOpen={sidebarOpen}
            setSidebarOpen={setSidebarOpen}
          />
          <div className="flex-1 flex flex-col min-h-0 scrollbar-stable">
            {/* Top bar with quick user/profile shortcut */}
            <div className="h-14 flex items-center justify-between px-4 border-b border-gray-200 dark:border-gray-800 bg-white/70 dark:bg-gray-900/70 backdrop-blur sticky top-0 z-10 shrink-0">
              <button
                type="button"
                className="md:hidden inline-flex items-center justify-center w-9 h-9 rounded-lg border border-gray-300 dark:border-gray-700 text-gray-700 dark:text-gray-100 bg-white dark:bg-gray-800 hover:bg-gray-100 dark:hover:bg-gray-700"
                onClick={() => setSidebarOpen(true)}
              >
                <span className="sr-only">Open menu</span>
                <Menu className="w-5 h-5" />
              </button>
              <div className="flex-1 flex justify-end">
                {user && (
                  <button
                    type="button"
                    onClick={() => navigateToPage('settings')}
                    className="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-100 hover:text-indigo-600"
                  >
                    <span className="inline-flex items-center justify-center w-7 h-7 rounded-full bg-indigo-600 text-white text-xs font-semibold mr-1">
                      {user.name?.[0] || 'U'}
                    </span>
                    <span className="hidden sm:inline">View profile / Settings</span>
                  </button>
                )}
              </div>
            </div>
            <div className="p-6 lg:p-8">
              {currentPage === 'dashboard' && <Dashboard />}
              {currentPage === 'customerList' && <CustomerList />}
              {currentPage === 'registerCustomer' && <RegisterCustomer />}
              {currentPage === 'branches' && <BranchList />}
              {currentPage === 'registerBranch' && <RegisterBranch />}
              {currentPage === 'request' && (canRequestDebit ? <RequestDirectDebit /> : <Dashboard />)}
              {currentPage === 'liquidate' && (canLiquidateMandate ? <LiquidateMandate /> : <Dashboard />)}
              {currentPage === 'restructure' && (canRestructureMandate ? <RestructureMandate /> : <Dashboard />)}
              {currentPage === 'mandateStatus' && (canLookupMandateStatus ? <MandateStatus /> : <Dashboard />)}
              {currentPage === 'mandateReports' && <Reports mode="mandates" />}
              {currentPage === 'paymentReports' && <Reports mode="payments" />}
              {currentPage === 'customerReports' && <CustomerReports />}
              {currentPage === 'monthlyCollectionReport' && <MonthlyCollectionReport />}
              {currentPage === 'collectionExceptions' && <CollectionReports mode="collection-exceptions" />}
              {currentPage === 'periodCollection' && <CollectionReports />}
              {currentPage === 'users' && <UsersManagement />}
              {currentPage === 'userRegistration' && <UserRegistration />}
              {currentPage === 'settings' && <SettingsPage />}
              {currentPage === 'systemPanel' && <SystemPanel />}
              {currentPage === 'ipsecTunnels' && <IpsecTunnels />}
              {currentPage === 'ipsecTunnelConfig' && <IpsecTunnelConfig />}
              {currentPage === 'serverTerminal' && <ServerTerminal />}
              {currentPage === 'callbackAuditLog' && <CallbackAuditLog />}
              {currentPage === 'crdbRequestsLog' && <CrdbRequestsLog />}
              {currentPage === 'roles' && <RolesList />}
              {currentPage === 'auditLog' && <AuditLog />}
              {currentPage === 'apiDocs' && <ApiDocs />}
            </div>
          </div>
        </div>
      </div>
    </AppContext.Provider>
  );
}
