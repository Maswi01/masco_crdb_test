import React, { useEffect, useState } from 'react';
import { Activity, Server, Plus, Eye, EyeOff, Settings } from 'lucide-react';
import Swal from 'sweetalert2';
import { useApp } from '../context/AppContext';
import { LogViewer } from './LogViewer';
import { fetchIpsecStatus, fetchIpsecTunnels, restartIpsec, updateIpsecTunnel, fetchIpsecTunnelLogs, isUserBusy } from '../api';

function healthClasses(health) {
  if (health === 'green') return 'bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-200';
  if (health === 'yellow') return 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200';
  if (health === 'red') return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200';
  return 'bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-200';
}

function formatBytes(value) {
  if (!value) return '0 B';
  
  // If already formatted with unit, return as-is
  if (typeof value === 'string' && /[KMGT]?B$/.test(value)) {
    return value;
  }
  
  // If numeric, convert to bytes format
  const bytes = Number(value);
  if (isNaN(bytes) || bytes === 0) return '0 B';
  
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let size = bytes;
  let unitIndex = 0;
  
  while (size >= 1024 && unitIndex < units.length - 1) {
    size /= 1024;
    unitIndex++;
  }
  
  return `${size.toFixed(2)} ${units[unitIndex]}`;
}

const TUNNEL_GROUP_OVERRIDES_KEY = 'ipsecTunnelGroupOverrides';

function applyGroupOverrides(groups) {
  try {
    const raw = localStorage.getItem(TUNNEL_GROUP_OVERRIDES_KEY);
    if (!raw) return groups;
    const overrides = JSON.parse(raw);
    if (!overrides || typeof overrides !== 'object') return groups;

    const idToGroup = {};
    const newGroups = groups.map((g) => {
      const clone = { ...g, tunnels: [] };
      idToGroup[g.id] = clone;
      return clone;
    });

    groups.forEach((g) => {
      (g.tunnels || []).forEach((tunnel) => {
        const key = tunnel.id || tunnel.name;
        const targetId = overrides[key] || g.id;
        const targetGroup = idToGroup[targetId] || idToGroup[g.id] || newGroups[0];
        if (targetGroup) {
          targetGroup.tunnels.push(tunnel);
        }
      });
    });

    return newGroups;
  } catch {
    return groups;
  }
}

export function IpsecTunnels() {
  const { user, authToken, setCurrentPage } = useApp();
  const [tunnelGroups, setTunnelGroups] = useState([]);
  const [backendStatus, setBackendStatus] = useState({ output: '', error: '' });
  const [loading, setLoading] = useState(false);
  const [logViewerOpen, setLogViewerOpen] = useState(false);
  const [logViewerData, setLogViewerData] = useState({ title: '', logs: '' });

  const canView = Array.isArray(user?.permissions) && user.permissions.some((p) => p === 'system.read');

  useEffect(() => {
    if (!canView) return;

    const load = async (silent = false) => {
      try {
        if (!silent) setLoading(true);
        const [tunnels, raw] = await Promise.all([
          fetchIpsecTunnels(authToken).catch((err) => ({ error: err.message })),
          fetchIpsecStatus(authToken).catch((err) => ({ error: err.message })),
        ]);

        if (Array.isArray(tunnels) && !tunnels.error) {
          setTunnelGroups(applyGroupOverrides(tunnels));
        }

        if (raw && !raw.error) {
          setBackendStatus({ output: raw.output || raw.Output || '', error: '' });
        } else if (raw && raw.error) {
          setBackendStatus({ output: '', error: raw.error });
        }
      } catch (err) {
        setBackendStatus({ output: '', error: err.message || 'Unable to load ipsec status.' });
      } finally {
        if (!silent) setLoading(false);
      }
    };

    load();
    // Background auto-refresh every 10 seconds (silent; paused while typing)
    const interval = setInterval(() => { if (!isUserBusy()) load(true); }, 10000);
    return () => clearInterval(interval);
  }, [canView]);

  if (!canView) {
    return (
      <div className="w-full">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100 mb-4">IPSec Tunnels</h1>
        <p className="text-sm text-gray-600 dark:text-gray-400">
          You do not have permission to view IPsec tunnel configuration.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-8 w-full">
      <div className="flex items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <Activity className="w-7 h-7 text-indigo-600" />
          <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">IPSec Tunnels</h1>
        </div>
        <button
          type="button"
          onClick={() => setCurrentPage('ipsecTunnelConfig')}
          className="inline-flex items-center gap-1 px-4 py-2 rounded-full border border-indigo-600 text-indigo-600 text-sm font-semibold hover:bg-indigo-50 dark:hover:bg-indigo-900"
        >
          <Settings className="w-4 h-4" /> Configure
        </button>
      </div>

      {tunnelGroups.map((group) => (
        <section key={group.id} className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 space-y-4">
          <div className="flex items-center justify-between gap-4">
            <div className="flex items-center gap-2">
              <Server className="w-4 h-4 text-indigo-600" />
              <h2 className="font-semibold text-gray-900 dark:text-gray-100">{group.name}</h2>
            </div>
            <span className="text-xs text-gray-500 dark:text-gray-400">
              {(group.tunnels?.length ?? 0)} tunnel{(group.tunnels?.length ?? 0) === 1 ? '' : 's'}
            </span>
          </div>

          {!group.tunnels || group.tunnels.length === 0 ? (
            <p className="text-xs text-gray-500 dark:text-gray-400">
              No tunnels defined for this service yet.
            </p>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {(group.tunnels || []).map((tunnel) => (
                <article
                  key={tunnel.id}
                  className="border border-gray-200 dark:border-gray-700 rounded-lg p-4 bg-gray-50 dark:bg-gray-900 space-y-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div>
                      <h3 className="font-semibold text-gray-900 dark:text-gray-100 text-sm">
                        {tunnel.name}
                      </h3>
                      <p className="text-xs text-gray-500 dark:text-gray-400">
                        {(tunnel.ikeVersion || tunnel.ike_version) || 'IKE'} • Tunnel Name
                      </p>
                    </div>
                    <span
                      className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium ${healthClasses(
                        tunnel.health,
                      )}`}
                    >
                      <span
                        className={`inline-block w-2 h-2 rounded-full ${
                          tunnel.health === 'green'
                            ? 'bg-green-500'
                            : tunnel.health === 'yellow'
                            ? 'bg-yellow-400'
                            : tunnel.health === 'red'
                            ? 'bg-red-500'
                            : 'bg-gray-400'
                        }`}
                      />
                      {tunnel.state || (tunnel.health === 'green' ? 'Connected' : tunnel.health === 'red' ? 'Down' : 'Unknown')}
                    </span>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-[11px] text-gray-700 dark:text-gray-300">
                    <div>
                      <p className="font-semibold text-gray-800 dark:text-gray-100 mb-0.5">Gateways</p>
                      <p>Local: {tunnel.localGateway || tunnel.local_gateway}</p>
                      <p>Remote: {tunnel.remoteGateway || tunnel.remote_gateway}</p>
                    </div>
                    <div>
                      <p className="font-semibold text-gray-800 dark:text-gray-100 mb-0.5">Subnets</p>
                      <p>Local: {(tunnel.localSubnets || tunnel.local_subnets || []).join(', ')}</p>
                      <p>Remote: {(tunnel.remoteSubnets || tunnel.remote_subnets || []).join(', ')}</p>
                    </div>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-[11px] text-gray-700 dark:text-gray-300">
                    <div>
                      <p className="font-semibold text-gray-800 dark:text-gray-100 mb-0.5">Phase 1</p>
                      <p>{tunnel.phase1 || tunnel.phase1_status}</p>
                    </div>
                    <div>
                      <p className="font-semibold text-gray-800 dark:text-gray-100 mb-0.5">Phase 2</p>
                      <p>{tunnel.phase2 || tunnel.phase2_status}</p>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-3 text-[11px] text-gray-700 dark:text-gray-300">
                      <span className="font-semibold text-gray-800 dark:text-gray-100">Traffic:</span>
                      <span>{formatBytes(tunnel.trafficOut || tunnel.bytes_out || tunnel.bytesOut || tunnel.traffic_out || 0)} ↑</span>
                      <span>{formatBytes(tunnel.trafficIn || tunnel.bytes_in || tunnel.bytesIn || tunnel.traffic_in || 0)} ↓</span>
                      <span className="text-gray-500 dark:text-gray-400">Last established: {tunnel.lastEstablished || tunnel.last_established || 'n/a'}</span>
                      <span className="text-gray-500 dark:text-gray-400">Uptime: {tunnel.uptime}</span>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-[11px] text-gray-700 dark:text-gray-300">
                    <div>
                      <p className="font-semibold text-gray-800 dark:text-gray-100 mb-0.5">Config & Secrets</p>
                      <p>
                        Local ID: {tunnel.localId || tunnel.local_id || 'unknown'}
                      </p>
                      <p>
                        Remote Gateway (setting): {tunnel.remoteGateway || tunnel.remote_gateway || 'unknown'}
                      </p>
                    </div>
                    <div>
                      <p>
                        <span className="font-semibold">PSK:</span>{' '}
                        {tunnel.pskPresent || tunnel.psk_present
                          ? '•••••••• (configured)'
                          : 'not set'}
                      </p>
                    </div>
                  </div>

                  <div className="flex justify-between items-center pt-2 border-t border-gray-200 dark:border-gray-700 mt-1">
                    <div className="space-x-2 text-[11px]">
                      <button
                        type="button"
                        onClick={async () => {
                          try {
                            const res = await restartIpsec(authToken);
                            Swal.fire({
                              icon: res.ok ? 'success' : 'warning',
                              title: 'IPsec restart triggered',
                              text: res.output || 'Restart command issued on backend.',
                            });
                          } catch (err) {
                            Swal.fire({
                              icon: 'error',
                              title: 'IPsec restart failed',
                              text: err.message || 'Unable to restart IPsec.',
                            });
                          }
                        }}
                        className="px-2 py-1 rounded-md border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-800"
                      >
                        Restart
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          try {
                            const res = await fetchIpsecTunnelLogs(tunnel.name, authToken);
                            const output = res.output || res.Output || '';
                            setLogViewerData({
                              title: `Logs for ${tunnel.name}`,
                              logs: output || 'No log lines found for this tunnel.',
                            });
                            setLogViewerOpen(true);
                          } catch (err) {
                            Swal.fire({
                              icon: 'error',
                              title: 'Failed to load logs',
                              text: err.message || 'Unable to fetch tunnel logs from backend.',
                            });
                          }
                        }}
                        className="px-2 py-1 rounded-md border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-800"
                      >
                        View Logs
                      </button>
                      <button
                        type="button"
                        onClick={() => setCurrentPage('ipsecTunnelConfig', { tunnel, group })}
                        className="px-2 py-1 rounded-md border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-800"
                      >
                        Edit
                      </button>
                    </div>
                    <span className="text-[10px] text-gray-500 dark:text-gray-400">
                      Health: {tunnel.health.toUpperCase()}
                    </span>
                  </div>
                </article>
              ))}
            </div>
          )}
        </section>
      ))}

      <section className="bg-white dark:bg-gray-800 rounded-lg shadow p-6 space-y-3">
        <h2 className="font-semibold text-gray-900 dark:text-gray-100 flex items-center gap-2">
          <Activity className="w-4 h-4 text-indigo-600" />
          Backend ipsec status (raw)
        </h2>
        <p className="text-xs text-gray-600 dark:text-gray-400">
          This is the raw output from <code className="font-mono">ipsec status</code> on the backend host, for debugging.
        </p>
        {loading && (
          <p className="text-xs text-gray-500 dark:text-gray-400">Loading ipsec status...</p>
        )}
        {backendStatus.error && (
          <p className="text-xs text-red-500">{backendStatus.error}</p>
        )}
        {backendStatus.output && (
          <pre className="text-xs whitespace-pre-wrap bg-gray-50 dark:bg-gray-900 border border-gray-200 dark:border-gray-700 rounded-lg p-3 max-h-64 overflow-auto">
            {backendStatus.output}
          </pre>
        )}
      </section>

      <LogViewer
        isOpen={logViewerOpen}
        onClose={() => setLogViewerOpen(false)}
        title={logViewerData.title}
        logs={logViewerData.logs}
      />
    </div>
  );
}
