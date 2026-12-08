import { defineConfig } from '../web/node_modules/@playwright/test/index.mjs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next'
const webURL = `http://127.0.0.1:${process.env.WEB_PORT ?? 5180}`
const apiURL = `http://${process.env.XHSKY_ADDR ?? '127.0.0.1:' + (process.env.API_PORT ?? 8090)}`
const root = fileURLToPath(new URL('..', import.meta.url))
export default defineConfig({
  testDir: '.',
  testMatch: '*.spec.ts',
  fullyParallel: false,
  workers: 1,
  timeout: 45000,
  expect: { timeout: 8000 },
  outputDir: join(verify, 'r05-playwright-results'),
  reporter: [['list'], ['json', { outputFile: join(verify, 'r05-playwright-report.json') }]],
  use: {
    actionTimeout: 8000,
    baseURL: webURL,
    viewport: { width: 1440, height: 1000 },
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
    launchOptions: { args: ['--no-sandbox'] },
  },
  webServer: [
    {
      command: 'make api-e2e',
      cwd: root,
      url: `${apiURL}/api/health`,
      reuseExistingServer: process.env.XHSKY_REUSE_E2E === '1',
      timeout: 30000,
    },
    {
      command: 'make web-e2e',
      cwd: root,
      url: webURL,
      reuseExistingServer: process.env.XHSKY_REUSE_E2E === '1',
      timeout: 30000,
    },
  ],
})
