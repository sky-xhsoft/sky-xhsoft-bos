import { crmQuoteTemplate, crmReports } from './crm-fixture'
import { readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import {
  expect,
  test,
  type Page,
  type Request,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await page.waitForLoadState('networkidle')
}

async function open(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

for (const width of [1440, 390]) {
  test(`CX-19 CRM 报价单已有 JRXML 可预览及下载 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await login(page)
    const errors: string[] = []
    page.on('response', (res) => {
      if (res.status() >= 400) errors.push(`${res.status()} ${res.url()}`)
    })
    await open(page, 're_report')
    await page.getByRole('button', { name: `打开记录 ${crmQuoteTemplate()}`, exact: true }).click()
    const dialog = page.locator('.arco-modal:visible').last()
    const file = dialog.locator('.bc-file')
    const name = 'quote.jrxml'
    await expect(file.getByText(name, { exact: true })).toBeVisible()
    const details = file.getByText(/\d+ B · 修改于 \d{4}-\d{2}-\d{2}/)
    await expect(details).toBeVisible()
    const size = Number((await details.textContent())?.match(/\d+/)?.[0])
    expect(size).toBeGreaterThan(0)
    await expect(file.getByRole('button', { name: '替换', exact: true })).toBeVisible()
    await expect(file.getByRole('button', { name: '删除', exact: true })).toHaveCount(0)
    async function shot(state: string) {
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
        .toBe(0)
      await page.screenshot({
        path: join(process.env.VERIFY_DIR!, `CX-19-${state}-${width}.png`),
        animations: 'disabled',
      })
    }

    await file.scrollIntoViewIfNeeded()
    await shot('attachment')
    await file.getByRole('button', { name: '预览', exact: true }).click()
    const preview = page
      .locator('.arco-modal:visible')
      .filter({ has: page.locator('pre.bc-file-source') })
    const source = preview.locator('pre')
    await expect(preview.getByText(name, { exact: true })).toBeVisible()
    await expect(source).toContainText('<jasperReport')
    await expect(preview.locator('textarea, [contenteditable="true"], iframe')).toHaveCount(0)
    expect(await source.evaluate((pre) => pre.scrollWidth - pre.clientWidth)).toBe(0)
    const xml = await source.textContent()
    expect(Buffer.byteLength(xml!)).toBe(size)
    await shot('preview')
    await preview.getByRole('button', { name: 'Close', exact: true }).click()
    const downloading = page.waitForEvent('download')
    await file.getByRole('link', { name: '下载定义文件' }).click()
    const download = await downloading
    expect(download.suggestedFilename()).toBe(name)
    expect(await readFile((await download.path())!, 'utf-8')).toBe(xml)
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
    await open(page, `ba_report_${crmReports()['销售漏斗']}`)
    await expect(page.getByTestId('ba-runtime')).toHaveAttribute('aria-busy', 'false')
    await shot('report')
    expect(errors).toEqual([])
  })
}

test('CX-19 逐项打开所有侧栏菜单，虚拟页无动作请求且全站无错误事件', async ({ page }) => {
  test.setTimeout(360000)
  await login(page)
  const entries = (await (await page.request.get('/api/menu')).json()) as {
    module: number
    table: string
    label: string
    action?: { enabled: boolean }
  }[]
  expect(entries.filter((item) => item.module === 3)).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ table: `ba_report_${crmReports()['销售漏斗']}` }),
      expect.objectContaining({ table: `ba_report_${crmReports()['客户分布']}` }),
    ]),
  )
  const failures: { entry: string; status: number; method: string; url: string }[] = []
  const actionRequests: string[] = []
  const visited: { table: string; label: string; opened: boolean }[] = []
  const pending = new Map<Request, string>()
  let entry = '初始页面'
  let lastActivity = Date.now()
  page.on('request', (request) => {
    pending.set(request, entry)
    lastActivity = Date.now()
    const path = new URL(request.url()).pathname
    if (/^\/api\/b\/actions\/(ba_report_\d+|mu_favorite|u_favorite)$/.test(path))
      actionRequests.push(path)
  })
  page.on('response', (response) => {
    if (response.status() >= 400)
      failures.push({
        entry: pending.get(response.request()) ?? entry,
        status: response.status(),
        method: response.request().method(),
        url: response.url(),
      })
  })
  function settled(request: Request) {
    pending.delete(request)
    lastActivity = Date.now()
  }
  page.on('requestfinished', settled)
  page.on('requestfailed', settled)
  async function idle() {
    await expect.poll(() => pending.size === 0 && Date.now() - lastActivity >= 200).toBe(true)
  }
  await page.evaluate(() => {
    document.body.dataset.apiErrors = '0'
    window.addEventListener('xhsky-api-error', () => {
      document.body.dataset.apiErrors = String(Number(document.body.dataset.apiErrors) + 1)
    })
  })
  try {
    // Scan the report module first, including any additional published runtime reports.
    for (const item of [...entries].sort(
      (a, b) => Number(b.module === 3) - Number(a.module === 3),
    )) {
      entry = item.table
      await revealMenu(page, entry)
      const leaf = page.locator(`aside [data-table="${entry}"]`).last()
      if (item.action?.enabled === false) {
        await expect(leaf.locator('button')).toBeDisabled()
        visited.push({ table: entry, label: item.label, opened: false })
        continue
      }
      await leaf.click()
      if (item.action) {
        await idle()
        const dialog = page.locator('.f-menu-action-modal:visible')
        if (await dialog.isVisible()) {
          await expect(dialog.getByText(item.label, { exact: true }).first()).toBeVisible()
          await dialog
            .locator('.dialog-actions')
            .getByRole('button', { name: /^(关闭|取消)$/ })
            .click()
        }
      } else {
        await expect(
          page
            .locator('main.workspace')
            .getByRole('heading', {
              name: item.label,
              exact: true,
            })
            .first(),
        ).toBeVisible()
      }
      await idle()
      visited.push({ table: entry, label: item.label, opened: true })
    }
  } finally {
    const apiErrors = await page.locator('body').getAttribute('data-api-errors')
    await writeFile(
      join(process.env.VERIFY_DIR!, 'cx19-menu-responses.json'),
      JSON.stringify(
        {
          visited,
          failures,
          actionRequests,
          apiErrors,
        },
        null,
        2,
      ) + '\n',
    )
  }
  expect(visited).toHaveLength(entries.length)
  expect(failures).toEqual([])
  expect(actionRequests).toEqual([])
  await expect(page.locator('body')).toHaveAttribute('data-api-errors', '0')
})
