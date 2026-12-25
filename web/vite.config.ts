import { fileURLToPath, URL } from 'node:url';

import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    host: '0.0.0.0',
    port: Number(process.env.VITE_PORT || 5666),
    proxy: {
      '/api': {
        target: process.env.VITE_GATEWAY_URL || 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
      // Route /admin-api through the gateway by default so JWT enforcement and
      // proxy behavior match production; set VITE_CONTROL_URL only to bypass it.
      '/admin-api': {
        target:
          process.env.VITE_CONTROL_URL ||
          process.env.VITE_GATEWAY_URL ||
          'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    chunkSizeWarningLimit: 1600,
  },
});
