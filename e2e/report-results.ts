import { spawn, type ChildProcess } from 'node:child_process'
import { once } from 'node:events'
import { fileURLToPath } from 'node:url'
import { test, type Page } from '../web/node_modules/@playwright/test/index.mjs'

export function reportWorker() {
  let worker: ChildProcess | undefined
  test.beforeAll(async () => {
    worker = spawn(
      process.env.XHSKY_BIN ?? fileURLToPath(new URL('../bin/xh-sky-e2e', import.meta.url)),
      ['worker'],
      {
        cwd: fileURLToPath(new URL('../server', import.meta.url)),
        env: { ...process.env, DATABASE_URL: process.env.E2E_DATABASE_URL, XHSKY_WORKERS: '1' },
        stdio: 'inherit',
      },
    )
    await once(worker, 'spawn')
  })
  test.afterAll(async () => {
    if (worker && worker.exitCode === null && worker.signalCode === null) {
      worker.kill('SIGTERM')
      await once(worker, 'exit')
    }
  })
}

export async function openReportResult(page: Page) {
  await page
    .getByTestId('ba-runtime')
    .getByRole('button', { name: /\.cus$/ })
    .first()
    .click()
  return page.getByTestId('report-pivot')
}

export async function closeReportResult(page: Page) {
  await page.locator('.arco-modal:visible').last().locator('.arco-modal-close-btn').click()
}
