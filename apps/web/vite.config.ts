import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

const devProxyTarget = process.env.PEERDROP_DEV_PROXY_TARGET ?? 'http://127.0.0.1:8080';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/healthz': devProxyTarget,
      '/readyz': devProxyTarget,
      '/api': devProxyTarget,
      '/ws': {
        target: devProxyTarget,
        ws: true,
      },
    },
  },
  preview: {
    port: 4173,
    strictPort: true,
    proxy: {
      '/healthz': devProxyTarget,
      '/readyz': devProxyTarget,
      '/api': devProxyTarget,
      '/ws': {
        target: devProxyTarget,
        ws: true,
      },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    restoreMocks: true,
    css: false,
  },
});
