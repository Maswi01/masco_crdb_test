import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react-swc';
import { VitePWA } from 'vite-plugin-pwa';
import { readdirSync } from 'node:fs';
import { resolve } from 'node:path';

const htmlInputs = Object.fromEntries(
  readdirSync(process.cwd())
    .filter((file) => file.endsWith('.html'))
    .map((file) => [file.replace(/\.html$/, ''), resolve(process.cwd(), file)])
);

export default defineConfig({
  plugins: [
    react(),
    {
      // Inject Apple/Microsoft PWA meta tags into every HTML entry.
      // vite-plugin-pwa already injects <link rel="manifest"> and theme-color.
      name: 'masco-pwa-meta',
      transformIndexHtml(html) {
        const tags = [
          '<meta name="theme-color" content="#1e3a8a" />',
          '<link rel="apple-touch-icon" href="/icons/apple-touch-icon.png" />',
          '<meta name="apple-mobile-web-app-capable" content="yes" />',
          '<meta name="apple-mobile-web-app-status-bar-style" content="default" />',
          '<meta name="apple-mobile-web-app-title" content="MASCO MANDATE" />',
          '<meta name="mobile-web-app-capable" content="yes" />',
          '<meta name="msapplication-TileColor" content="#1e3a8a" />',
        ];
        // Add favicon only if the page doesn't already declare one.
        if (!/rel=["']icon["']/i.test(html)) {
          tags.unshift('<link rel="icon" type="image/png" sizes="32x32" href="/icons/favicon-32.png" />');
          tags.unshift('<link rel="icon" type="image/png" sizes="192x192" href="/icons/icon-192.png" />');
        }
        return html.replace('</head>', `    ${tags.join('\n    ')}\n  </head>`);
      },
    },
    VitePWA({
      registerType: 'autoUpdate',
      injectRegister: false, // we register manually in main.jsx
      includeAssets: [
        'icons/favicon-32.png',
        'icons/apple-touch-icon.png',
      ],
      manifest: {
        name: 'MASCO MANDATE',
        short_name: 'MASCO MANDATE',
        description: 'MASCO Finance Direct Debit Mandate Management',
        theme_color: '#1e3a8a',
        background_color: '#ffffff',
        display: 'standalone',
        orientation: 'portrait',
        scope: '/',
        start_url: '/',
        lang: 'en',
        icons: [
          { src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
          { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
          { src: '/icons/icon-512-maskable.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        // Precache only static build assets. Never HTML or API responses:
        // keeps auth/session UI always fresh and prevents sensitive
        // financial data from being persisted to disk cache.
        globPatterns: ['**/*.{js,css,woff,woff2,ttf,svg,png,ico}'],
        globIgnores: ['**/*.html'],
        navigateFallback: null,
        runtimeCaching: [],
        cleanupOutdatedCaches: true,
        clientsClaim: true,
        skipWaiting: true,
        navigateFallbackDenylist: [/^\/api\//, /^\/auth\//],
      },
      devOptions: {
        enabled: false,
      },
    }),
  ],
  build: {
    chunkSizeWarningLimit: 1000,
    rollupOptions: {
      input: htmlInputs,
    },
  },
});
