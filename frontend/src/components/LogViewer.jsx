import React, { useState, useMemo } from 'react';
import { X, Copy, Search, Download } from 'lucide-react';

export function LogViewer({ isOpen, onClose, title, logs }) {
  const [searchTerm, setSearchTerm] = useState('');
  const [copied, setCopied] = useState(false);

  const filteredLogs = useMemo(() => {
    if (!searchTerm.trim()) return logs;
    const term = searchTerm.toLowerCase();
    return logs
      .split('\n')
      .filter((line) => line.toLowerCase().includes(term))
      .join('\n');
  }, [logs, searchTerm]);

  const handleCopy = () => {
    navigator.clipboard.writeText(logs);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const handleDownload = () => {
    const element = document.createElement('a');
    const file = new Blob([logs], { type: 'text/plain' });
    element.href = URL.createObjectURL(file);
    element.download = `${title.replace(/\s+/g, '_')}_logs.txt`;
    document.body.appendChild(element);
    element.click();
    document.body.removeChild(element);
  };

  if (!isOpen) return null;

  return (
    <div className="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50 p-4">
      <div className="bg-white dark:bg-gray-800 rounded-lg shadow-2xl w-full max-w-4xl max-h-[90vh] flex flex-col">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-gray-200 dark:border-gray-700 p-4">
          <div>
            <h2 className="text-xl font-bold text-gray-900 dark:text-gray-100">{title}</h2>
            <p className="text-xs text-gray-500 dark:text-gray-400 mt-1">
              {logs.split('\n').length} log entries
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
          >
            <X className="w-6 h-6" />
          </button>
        </div>

        {/* Search Bar */}
        <div className="border-b border-gray-200 dark:border-gray-700 p-4 space-y-2">
          <div className="relative flex items-center gap-2">
            <Search className="absolute left-3 w-4 h-4 text-gray-400" />
            <input
              id="log-search"
              name="logSearch"
              type="text"
              value={searchTerm}
              onChange={(e) => setSearchTerm(e.target.value)}
              autoComplete="off"
              spellCheck="false"
              onFocus={(e) => e.target.setAttribute('autocomplete', 'off')}
              placeholder="Search logs..."
              className="w-full pl-10 pr-4 py-2 border border-gray-300 dark:border-gray-600 rounded-lg bg-white dark:bg-gray-900 text-gray-900 dark:text-gray-100 text-sm"
            />
            <span className="text-xs text-gray-500 dark:text-gray-400 whitespace-nowrap">
              {searchTerm ? `${filteredLogs.split('\n').filter(Boolean).length} / ` : ''}
              {logs.split('\n').length} lines
            </span>
          </div>
        </div>

        {/* Logs Content */}
        <div className="flex-1 overflow-y-auto bg-gray-50 dark:bg-gray-900 p-4">
          <pre className="text-xs font-mono text-gray-800 dark:text-gray-200 whitespace-pre-wrap wrap-break-word leading-relaxed">
            {filteredLogs || 'No logs available.'}
          </pre>
        </div>

        {/* Footer */}
        <div className="border-t border-gray-200 dark:border-gray-700 bg-gray-50 dark:bg-gray-800 p-4 flex gap-2 justify-end">
          <button
            type="button"
            onClick={handleDownload}
            className="flex items-center gap-2 px-3 py-2 rounded-lg border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-700 text-sm font-medium"
          >
            <Download className="w-4 h-4" />
            Download
          </button>
          <button
            type="button"
            onClick={handleCopy}
            className={`flex items-center gap-2 px-3 py-2 rounded-lg text-sm font-medium transition ${
              copied
                ? 'bg-green-600 text-white'
                : 'border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-700'
            }`}
          >
            <Copy className="w-4 h-4" />
            {copied ? 'Copied!' : 'Copy'}
          </button>
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2 rounded-lg bg-indigo-600 text-white hover:bg-indigo-700 text-sm font-medium"
          >
            Close
          </button>
        </div>
      </div>
    </div>
  );
}
