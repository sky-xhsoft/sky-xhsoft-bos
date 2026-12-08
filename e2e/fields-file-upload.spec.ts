import { publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
const pdf = Buffer.from(
  '%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 0 /Kids [] >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n',
)
async function call(page: Page, path: string, body?: unknown, method = body ? 'PATCH' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function capture(page: Page, field: Locator, state: string, width: number) {
  await field.scrollIntoViewIfNeeded()
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBe(0)
  await page.screenshot({ path: `${verify}/CX2F-${state}-${width}.png`, animations: 'disabled' })
}
async function attachmentColumn(page: Page) {
  await page.waitForLoadState('networkidle')
  const list = page.locator('main .data-table').first()
  const scroll = list.locator('.ag-body-horizontal-scroll-viewport').first()
  const max = await scroll.evaluate((el) => el.scrollWidth - el.clientWidth)
  for (let left = 0; left <= max + 200; left += 200) {
    await scroll.evaluate(
      (el, value) => {
        el.scrollLeft = value
      },
      Math.min(left, max),
    )
    await page.waitForTimeout(60)
    const target = list.locator('.ag-cell[col-id="attachment"]').first()
    if (await target.count()) {
      const box = await target.boundingBox()
      const pinned = await list.locator('.ag-header-cell[col-id="open"]').boundingBox()
      if (box && pinned) {
        const delta = box.x - (pinned.x + pinned.width + 4)
        await scroll.evaluate((el, value) => {
          el.scrollLeft += value
        }, delta)
        await expect(target).toBeVisible()
        return
      }
    }
  }
  throw new Error('未找到附件列')
}
for (const width of [1440, 390]) {
  test(`CX2 附件PDF上传保存、只读下载、列表名称与行内替换 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '系统管理', exact: true }).first().click()
    const created = await call(
      page,
      '/data/q4_test_fields',
      { name: `附件演示${width}`, attachment: 'https://example.com/manual.pdf' },
      'POST',
    )
    const path = `/data/q4_test_fields/${created.id}`
    try {
      const meta = await call(page, '/meta/q4_test_fields')
      expect(meta.fields.find((f: { key: string }) => f.key === 'attachment').display_type).toBe(
        'file',
      )
      await revealMenu(page, 'q4_test_fields')
      await page.locator('aside [data-table="q4_test_fields"]').last().click()
      await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
      const modal = page.locator('.record-modal:visible')
      const field = modal.locator('[data-field-key="attachment"]')
      await expect(field.locator('.file-name')).toHaveText('manual.pdf')
      await capture(page, field, 'external', width)
      await field.getByRole('button', { name: '清除 附件', exact: true }).click()
      await expect(field.getByRole('button', { name: '上传附件 附件', exact: true })).toBeVisible()
      await capture(page, field, 'empty', width)
      await field.locator('input[type=file]').setInputFiles({
        name: '伪装.pdf',
        mimeType: 'application/pdf',
        buffer: Buffer.from('<html><script>alert(1)</script></html>'),
      })
      await expect(field.getByRole('alert')).toContainText('文件类型不支持')
      await capture(page, field, 'error', width)
      await field
        .locator('input[type=file]')
        .setInputFiles({ name: `操作手册-${width}.pdf`, mimeType: 'application/pdf', buffer: pdf })
      await expect(field.locator('.file-name')).toHaveText(`操作手册-${width}.pdf`)
      const url = await field.getByRole('link', { name: '下载', exact: true }).getAttribute('href')
      expect(url).toMatch(/^\/api\/files\/[0-9a-f]{32}$/)
      await expect(field).toContainText(`${pdf.length} B`)
      await capture(page, field, 'uploaded', width)
      const saved = page.waitForResponse(
        (r) => new URL(r.url()).pathname === '/api' + path && r.request().method() === 'PATCH',
      )
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      expect((await saved).status()).toBe(200)
      expect((await call(page, path)).attachment).toBe(url)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      const modelRoute = (url: URL) =>
        url.pathname === '/api/meta/q4_test_fields' ||
        (url.pathname.startsWith('/api/data/q4_test_fields') &&
          url.searchParams.get('screen') === '1')
      await page.route(modelRoute, async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        const model = data.model ?? data
        model.display.object.defaultaction = 'VIEW'
        await route.fulfill({ response, json: data })
      })
      await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
      const link = field.locator('a.attachment-link')
      await expect(link).toHaveText(`操作手册-${width}.pdf`)
      await expect(field.locator('input[type=file]')).toHaveCount(0)
      await capture(page, field, 'readonly', width)
      const downloading = page.waitForEvent('download')
      await link.click()
      const download = await downloading
      expect(download.suggestedFilename()).toBe(`操作手册-${width}.pdf`)
      expect(await download.failure()).toBeNull()
      const response = await page.request.get(url!)
      expect(response.headers()['content-disposition']).toContain("attachment; filename*=UTF-8''")
      expect(await response.body()).toEqual(pdf)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await page.unroute(modelRoute)
      await attachmentColumn(page)
      const cell = page.locator(`.ag-row[row-id="${created.id}"] .ag-cell[col-id="attachment"]`)
      await expect(cell.getByRole('link')).toContainText(`操作手册-${width}.pdf`)
      await expect(cell).not.toContainText('/api/files/')
      await capture(page, cell, 'list', width)
      const listDownload = page.waitForEvent('download')
      await cell.getByRole('link').click()
      expect((await listDownload).suggestedFilename()).toBe(`操作手册-${width}.pdf`)
      await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
      await attachmentColumn(page)
      await page.getByRole('button', { name: `编辑附件 ${created.id}`, exact: true }).click()
      const inline = page.locator('.arco-modal:visible').filter({ hasText: '编辑 - 附件' })
      await inline
        .locator('input[type=file]')
        .setInputFiles({ name: `行内替换-${width}.pdf`, mimeType: 'application/pdf', buffer: pdf })
      await expect(inline.locator('.file-name')).toHaveText(`行内替换-${width}.pdf`)
      await inline.getByRole('button', { name: '确定', exact: true }).click()
      const inlineSaved = page.waitForResponse(
        (r) => r.request().method() === 'PATCH' && new URL(r.url()).pathname === '/api' + path,
      )
      await page.getByRole('button', { name: '保存修改 (1)', exact: true }).click()
      expect((await inlineSaved).status()).toBe(200)
      const row = await call(page, path)
      expect(row.attachment).not.toBe(url)
      expect((await (await page.request.get(row.attachment + '?metadata=1')).json()).filename).toBe(
        `行内替换-${width}.pdf`,
      )
    } finally {
      await call(page, path, undefined, 'DELETE')
    }
  })
}
