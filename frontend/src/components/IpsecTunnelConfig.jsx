import React, { useEffect, useState } from 'react';
import { Server, Eye, EyeOff, ArrowLeft } from 'lucide-react';
import Swal from 'sweetalert2';
import { useApp } from '../context/AppContext';
import { fetchIpsecTunnels, updateIpsecTunnel, restartIpsec } from '../api';

export function IpsecTunnelConfig() {
  const { setCurrentPage, authToken, user, pageParams } = useApp();
  const [tunnelGroups, setTunnelGroups] = useState([]);
  const [selectedTunnel, setSelectedTunnel] = useState(null);
  const [showPsk, setShowPsk] = useState(false);
  const [loading, setLoading] = useState(true);
  const [formData, setFormData] = useState({
    groupId: '',
    name: '',
    localGateway: '',
    remoteGateway: '',
    localSubnets: '',
    remoteSubnets: '',
    localId: '',
    remoteId: '',
    psk: '',
    restartAfterSave: false,
  });

  const canView = Array.isArray(user?.permissions) && user.permissions.some((p) => p === 'system.config');

  useEffect(() => {
    if (!canView) return;

    const load = async () => {
      try {
        setLoading(true);
        const data = await fetchIpsecTunnels(authToken);
        if (Array.isArray(data)) {
          setTunnelGroups(data);
          
          // If tunnel was passed via pageParams, auto-select it
          if (pageParams?.tunnel && pageParams?.group) {
            const localSubnetsStr = (pageParams.tunnel.localSubnets || pageParams.tunnel.local_subnets || []).join(', ');
            const remoteSubnetsStr = (pageParams.tunnel.remoteSubnets || pageParams.tunnel.remote_subnets || []).join(', ');
            
            setSelectedTunnel({
              tunnelKey: pageParams.tunnel.id || pageParams.tunnel.name,
              tunnel: pageParams.tunnel,
              group: pageParams.group,
            });
            
            setFormData({
              groupId: pageParams.group.id,
              name: pageParams.tunnel.name,
              localGateway: pageParams.tunnel.localGateway || pageParams.tunnel.local_gateway || '',
              remoteGateway: pageParams.tunnel.remoteGateway || pageParams.tunnel.remote_gateway || '',
              localSubnets: localSubnetsStr,
              remoteSubnets: remoteSubnetsStr,
              localId: pageParams.tunnel.localId || pageParams.tunnel.local_id || '',
              remoteId: pageParams.tunnel.remoteId || pageParams.tunnel.remote_id || '',
              psk: pageParams.tunnel.psk || pageParams.tunnel.PSK || '',
              restartAfterSave: false,
            });
          }
        }
      } catch (err) {
        Swal.fire({ icon: 'error', title: 'Failed to load tunnels', text: err.message });
      } finally {
        setLoading(false);
      }
    };

    load();
  }, [canView, authToken]);

  const handleSelectTunnel = (group, tunnel) => {
    const localSubnetsStr = (tunnel.localSubnets || tunnel.local_subnets || []).join(', ');
    const remoteSubnetsStr = (tunnel.remoteSubnets || tunnel.remote_subnets || []).join(', ');
    
    setSelectedTunnel({
      tunnelKey: tunnel.id || tunnel.name,
      tunnel,
      group,
    });
    
    setFormData({
      groupId: group.id,
      name: tunnel.name,
      localGateway: tunnel.localGateway || tunnel.local_gateway || '',
      remoteGateway: tunnel.remoteGateway || tunnel.remote_gateway || '',
      localSubnets: localSubnetsStr,
      remoteSubnets: remoteSubnetsStr,
      localId: tunnel.localId || tunnel.local_id || '',
      remoteId: tunnel.remoteId || tunnel.remote_id || '',
      psk: tunnel.psk || tunnel.PSK || '',
      restartAfterSave: false,
    });
  };

  const handleCreateNew = () => {
    setSelectedTunnel(null);
    setFormData({
      groupId: tunnelGroups.length > 0 ? tunnelGroups[0].id : '',
      name: '',
      localGateway: '',
      remoteGateway: '',
      localSubnets: '',
      remoteSubnets: '',
      localId: '',
      remoteId: '',
      psk: '',
      restartAfterSave: false,
    });
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    if (!formData.name) {
      Swal.fire({ icon: 'warning', title: 'Validation', text: 'Tunnel name is required' });
      return;
    }

    try {
      const localSubnetsArr = formData.localSubnets
        ? formData.localSubnets.split(',').map((s) => s.trim()).filter(Boolean)
        : [];
      const remoteSubnetsArr = formData.remoteSubnets
        ? formData.remoteSubnets.split(',').map((s) => s.trim()).filter(Boolean)
        : [];

      await updateIpsecTunnel({
        name: formData.name,
        local_gateway: formData.localGateway || '',
        remote_gateway: formData.remoteGateway || '',
        local_subnets: localSubnetsArr,
        remote_subnets: remoteSubnetsArr,
        local_id: formData.localId || '',
        remote_id: formData.remoteId || '',
        psk: formData.psk || '',
      }, authToken);

      if (formData.restartAfterSave) {
        await restartIpsec(authToken);
        Swal.fire({
          icon: 'success',
          title: 'Tunnel updated & IPsec restarted',
          text: 'Configuration saved and IPsec service restarted.',
        });
      } else {
        Swal.fire({
          icon: 'success',
          title: 'Tunnel updated',
          text: 'Configuration saved. Restart IPsec to apply changes.',
        });
      }

      const updated = await fetchIpsecTunnels(authToken);
      if (Array.isArray(updated)) {
        setTunnelGroups(updated);
      }
      
      setSelectedTunnel(null);
    } catch (err) {
      Swal.fire({
        icon: 'error',
        title: 'Update failed',
        text: err.message || 'Unable to update tunnel configuration.',
      });
    }
  };

  if (!canView) {
    return (
      <div className="w-full">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100 mb-4">IPSec Tunnel Config</h1>
        <p className="text-sm text-gray-600 dark:text-gray-400">
          You do not have permission to configure IPsec tunnels.
        </p>
      </div>
    );
  }

  // If no tunnel was passed via params, show tunnel selection list
  if (!pageParams?.tunnel || !pageParams?.group) {
    return (
      <div className="w-full space-y-4">
        <div className="flex items-center gap-2 mb-6">
          <button
            type="button"
            onClick={() => setCurrentPage('ipsecTunnels')}
            className="inline-flex items-center gap-1 text-indigo-600 hover:text-indigo-700 font-semibold"
          >
            <ArrowLeft className="w-4 h-4" /> Back to Tunnels
          </button>
        </div>

        <div className="space-y-4">
          <h2 className="text-2xl font-bold text-gray-900 dark:text-gray-100">Edit Tunnel Configuration</h2>
          
          {tunnelGroups.length === 0 ? (
            <p className="text-gray-600 dark:text-gray-400">No tunnels configured yet.</p>
          ) : (
            <div className="space-y-3">
              <p className="text-sm text-gray-600 dark:text-gray-400">Select a tunnel to edit:</p>
              {tunnelGroups.map((group) => (
                <div key={group.id}>
                  <h3 className="font-semibold text-gray-700 dark:text-gray-300 text-sm mb-2">{group.name}</h3>
                  <div className="space-y-2">
                    {(group.tunnels || []).map((tunnel) => (
                      <button
                        key={tunnel.id || tunnel.name}
                        onClick={() => setCurrentPage('ipsecTunnelConfig', { tunnel, group })}
                        className="w-full text-left px-4 py-3 rounded-lg border border-gray-200 dark:border-gray-700 hover:bg-indigo-50 dark:hover:bg-indigo-900/20 transition"
                      >
                        <div className="flex items-center justify-between">
                          <span className="font-medium text-gray-900 dark:text-gray-100">{tunnel.name}</span>
                          <span className={`text-xs px-2 py-1 rounded ${
                            tunnel.health === 'green'
                              ? 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-300'
                              : 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-300'
                          }`}>
                            {tunnel.health === 'green' ? 'UP' : 'DOWN'}
                          </span>
                        </div>
                        <p className="text-xs text-gray-500 dark:text-gray-400 mt-1">
                          {tunnel.remoteGateway || tunnel.remote_gateway}
                        </p>
                      </button>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    );
  }

  // Tunnel is selected via pageParams - show edit form
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center gap-2 mb-6">
        <button
          type="button"
          onClick={() => setCurrentPage('ipsecTunnels')}
          className="inline-flex items-center gap-1 text-indigo-600 hover:text-indigo-700 font-semibold"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Tunnels
        </button>
      </div>

      <div className="bg-white dark:bg-gray-800 rounded-lg shadow p-6">
        <h2 className="text-2xl font-bold text-gray-900 dark:text-gray-100 mb-4">
          Edit Tunnel: {formData.name}
        </h2>
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid grid-cols-2 gap-4">
            <div>
              <label htmlFor="tunnel-group-select" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                Environment Group
              </label>
              <select
                id="tunnel-group-select"
                name="groupId"
                className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900"
                value={formData.groupId}
                onChange={(e) => setFormData((prev) => ({ ...prev, groupId: e.target.value }))}
              >
                <option value="">Select group</option>
                {tunnelGroups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="tunnel-name-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                Tunnel Name
              </label>
              <input
                id="tunnel-name-input"
                name="tunnelName"
                type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900"
                    value={formData.name}
                    disabled
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="local-gateway-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                    Local Gateway
                  </label>
                  <input
                    id="local-gateway-input"
                    name="localGateway"
                    type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900"
                    value={formData.localGateway}
                    onChange={(e) => setFormData((prev) => ({ ...prev, localGateway: e.target.value }))}
                  />
                </div>
                <div>
                  <label htmlFor="remote-gateway-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                    Remote Gateway
                  </label>
                  <input
                    id="remote-gateway-input"
                    name="remoteGateway"
                    type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900"
                    value={formData.remoteGateway}
                    onChange={(e) => setFormData((prev) => ({ ...prev, remoteGateway: e.target.value }))}
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="local-subnets-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                    Local Subnets (comma separated)
                  </label>
                  <input
                    id="local-subnets-input"
                    name="localSubnets"
                    type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900 text-sm"
                    value={formData.localSubnets}
                    onChange={(e) => setFormData((prev) => ({ ...prev, localSubnets: e.target.value }))}
                  />
                </div>
                <div>
                  <label htmlFor="remote-subnets-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                    Remote Subnets (comma separated)
                  </label>
                  <input
                    id="remote-subnets-input"
                    name="remoteSubnets"
                    type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900 text-sm"
                    value={formData.remoteSubnets}
                    onChange={(e) => setFormData((prev) => ({ ...prev, remoteSubnets: e.target.value }))}
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="local-id-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                    Local ID
                  </label>
                  <input
                    id="local-id-input"
                    name="localId"
                    type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900 text-sm"
                    value={formData.localId}
                    onChange={(e) => setFormData((prev) => ({ ...prev, localId: e.target.value }))}
                  />
                </div>
                <div>
                  <label htmlFor="remote-id-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                    Remote ID
                  </label>
                  <input
                    id="remote-id-input"
                    name="remoteId"
                    type="text"
                    className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900 text-sm"
                    value={formData.remoteId}
                    onChange={(e) => setFormData((prev) => ({ ...prev, remoteId: e.target.value }))}
                  />
                </div>
              </div>

              <div>
                <label htmlFor="psk-input" className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
                  Pre-Shared Key (PSK)
                </label>
                <div className="flex items-center gap-2">
                  <input
                    id="psk-input"
                    name="psk"
                    type={showPsk ? 'text' : 'password'}
                    className="flex-1 px-3 py-2 border rounded-md bg-white dark:bg-gray-900 text-sm"
                    placeholder="Leave blank to keep existing secret"
                    value={formData.psk}
                    onChange={(e) => setFormData((prev) => ({ ...prev, psk: e.target.value }))}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPsk((v) => !v)}
                    className="px-2 py-2 rounded-md border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-800"
                  >
                    {showPsk ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                </div>
              </div>

              <div className="flex items-center gap-2">
                <input
                  id="restart-after-save"
                  type="checkbox"
                  className="h-4 w-4 text-indigo-600 border-gray-300 rounded"
                  checked={formData.restartAfterSave}
                  onChange={(e) => setFormData((prev) => ({ ...prev, restartAfterSave: e.target.checked }))}
                />
                <label htmlFor="restart-after-save" className="text-sm text-gray-700 dark:text-gray-300">
                  Restart IPsec after save
                </label>
              </div>

              <div className="flex justify-end gap-3 pt-4">
                <button
                  type="button"
                  onClick={() => setCurrentPage('ipsecTunnels', null)}
                  className="px-4 py-2 rounded-md border border-gray-300 dark:border-gray-600 hover:bg-gray-100 dark:hover:bg-gray-800 font-semibold"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  className="px-4 py-2 rounded-md bg-indigo-600 text-white font-semibold hover:bg-indigo-700"
                >
                  Save Changes
                </button>
              </div>
            </form>
          </div>
        </div>
      );
}
