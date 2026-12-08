import React, { useState } from 'react';
import { TerminalSquare } from 'lucide-react';
import Swal from 'sweetalert2';
import { useApp } from '../context/AppContext';
import { runTerminalCommand } from '../api';

export function ServerTerminal() {
  const { user, authToken } = useApp();
  const [command, setCommand] = useState('');
  const [running, setRunning] = useState(false);
  const [history, setHistory] = useState([]);

  const canUse = Array.isArray(user?.permissions) && user.permissions.some((p) => p === 'system.terminal');

  const handleRun = async (e) => {
    e.preventDefault();
    const cmd = command.trim();
    if (!cmd || running) return;
    setRunning(true);
    try {
      const res = await runTerminalCommand(cmd, authToken);
      const entry = {
        time: new Date().toISOString(),
        command: cmd,
        ok: res.ok,
        output: res.output || '',
        error: res.error || '',
      };
      setHistory((prev) => [...prev, entry]);
    } catch (err) {
      Swal.fire({
        icon: 'error',
        title: 'Terminal command failed',
        text: err.message || 'Unable to run command.',
      });
    } finally {
      setRunning(false);
    }
  };

  if (!canUse) {
    return (
      <div className="w-full">
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100 mb-4">Server Terminal</h1>
        <p className="text-sm text-gray-600 dark:text-gray-400">
          You do not have permission to access the server terminal.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-6 w-full">
      <div className="flex items-center gap-2">
        <TerminalSquare className="w-7 h-7 text-indigo-600" />
        <h1 className="text-3xl font-bold text-gray-800 dark:text-gray-100">Server Terminal</h1>
      </div>
      <p className="text-xs text-gray-600 dark:text-gray-400 max-w-2xl">
        Run shell commands directly on the backend host. Use with carethis has the same power as an SSH session for the user running the backend service.
      </p>

      <form onSubmit={handleRun} className="space-y-3">
        <label htmlFor="terminal_command" className="block text-xs font-medium text-gray-700 dark:text-gray-200 mb-1">
          Command
        </label>
        <input
          id="terminal_command"
          name="command"
          className="w-full px-3 py-2 border rounded-md bg-white dark:bg-gray-900 text-xs font-mono"
          placeholder="e.g. tail -n 50 /var/log/syslog"
          value={command}
          onChange={(e) => setCommand(e.target.value)}
        />
        <button
          type="submit"
          disabled={running || !command.trim()}
          className="px-4 py-1.5 rounded-md bg-indigo-600 text-white text-xs font-semibold disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {running ? 'Running...' : 'Run Command'}
        </button>
      </form>

      <section className="bg-white dark:bg-gray-800 rounded-lg shadow p-4 space-y-3">
        <h2 className="font-semibold text-gray-900 dark:text-gray-100 text-sm">Command History</h2>
        {history.length === 0 && (
          <p className="text-xs text-gray-500 dark:text-gray-400">No commands run yet.</p>
        )}
        {history.length > 0 && (
          <div className="space-y-3 max-h-96 overflow-auto text-xs">
            {[...history].reverse().map((entry, idx) => (
              <article
                key={idx}
                className="border border-gray-200 dark:border-gray-700 rounded-md p-2 bg-gray-50 dark:bg-gray-900 space-y-1"
              >
                <div className="flex justify-between items-center gap-2">
                  <span className="font-mono text-[11px] truncate max-w-xs">$ {entry.command}</span>
                  <span className="text-[10px] text-gray-500 dark:text-gray-400">{entry.time}</span>
                </div>
                <div className="text-[11px] text-gray-600 dark:text-gray-300">
                  Status:{' '}
                  <span className={entry.ok ? 'text-green-600' : 'text-red-500'}>
                    {entry.ok ? 'OK' : 'Error'}
                  </span>
                </div>
                {(entry.output || entry.error) && (
                  <pre className="whitespace-pre-wrap font-mono bg-gray-100 dark:bg-black/40 border border-gray-200 dark:border-gray-700 rounded-md p-2 max-h-56 overflow-auto">
                    {entry.output || entry.error}
                  </pre>
                )}
              </article>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
