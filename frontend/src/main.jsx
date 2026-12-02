import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App.jsx';
import { PATH_TO_PAGE } from './navigation';
import './index.css';

const initialPage = PATH_TO_PAGE[window.location.pathname] || 'dashboard';

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <App initialPage={initialPage} />
  </React.StrictMode>
);

// PWA service worker registration (production only).
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  import('virtual:pwa-register')
    .then(({ registerSW }) => {
      registerSW({ immediate: true });
    })
    .catch(() => {
      // Ignore: PWA registration is non-critical.
    });
}
