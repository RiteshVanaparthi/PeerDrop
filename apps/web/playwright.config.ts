import { defineConfig, devices } from '@playwright/test';

// Dedicated, non-default ports keep the E2E stack from colliding with local
// development servers (and any unrelated service listening on 8080/4173).
// Override with PEERDROP_E2E_BACKEND_PORT / PEERDROP_E2E_APP_PORT if needed.
const backendPort = process.env.PEERDROP_E2E_BACKEND_PORT ?? '18080';
const appPort = process.env.PEERDROP_E2E_APP_PORT ?? '14173';
const backendURL = `http://127.0.0.1:${backendPort}`;
const appURL = `http://127.0.0.1:${appPort}`;

export default defineConfig({
  testDir: './tests/e2e',
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  workers: 1,
  reporter: process.env.CI ? [['html', { open: 'never' }], ['list']] : 'list',
  use: {
    baseURL: appURL,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  webServer: [
    {
      command: 'go run ./cmd/server',
      cwd: '../../services/signaling',
      url: `${backendURL}/healthz`,
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      env: {
        PEERDROP_ENV: 'development',
        SIGNALING_LISTEN_ADDR: `127.0.0.1:${backendPort}`,
        ALLOWED_ORIGINS: appURL,
        LOG_LEVEL: 'info',
      },
    },
    {
      command: `npm run dev -- --host 127.0.0.1 --port ${appPort} --strictPort`,
      url: appURL,
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      env: {
        PEERDROP_DEV_PROXY_TARGET: backendURL,
      },
    },
  ],
});
