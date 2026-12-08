import { publishConfigurationChange } from './meta-publish'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { writeFileSync } from 'node:fs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
async function call(page: Page, path: string, data?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method: data ? 'POST' : 'GET',
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf, 'Idempotency-Key': crypto.randomUUID() },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, data ? 'POST' : 'GET')
  return response.json()
}
async function capture(page: Page, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBeLessThanOrEqual(0)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await expect(page.locator('.workspace-footer, .sidebar-bottom')).toHaveCount(0)
  const fonts = await page
    .locator(
      '.app-shell input:visible, .arco-modal input:visible, .arco-select-view-value:visible, .arco-modal textarea:visible',
    )
    .evaluateAll((elements) =>
      elements
        .filter((el) => !el.classList.contains('arco-checkbox-target'))
        .map((el) => ({
          element: el.className,
          size: getComputedStyle(el).fontSize,
        }))
        .filter((el) => el.size !== '12px'),
    )
  expect(fonts).toEqual([])
  await page.evaluate(() => {
    window.scrollTo(0, 0)
    document.querySelectorAll('.arco-modal-body').forEach((el) => (el.scrollTop = 0))
  })
  await page.screenshot({
    path: `${verify}/U-${name}-${width}.png`,
    animations: 'disabled',
  })
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

test('U 紧凑布局、菜单手风琴记忆、弹窗及审批 1440 / 390 / 1257', async ({ page }) => {
  // Three widths plus an approval in one test: it took 43s of the default 45s before Q.
  test.setTimeout(90000)
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  // All synthetic workflow evidence is written only to the disposable E2E database.
  const name = `U审批-${Date.now().toString(36)}`
  const workflow = await call(page, '/data/au_process', {
    name,
    sys_table_id: 973000,
    filterobj: JSON.stringify({ name }),
  })
  const phase = await call(page, '/data/au_phase', {
    name: name + '-主管',
    au_process_id: workflow.id,
    orderno: 10,
    permit_num: 1,
  })
  await call(page, '/data/au_phase_user', {
    au_phase_id: phase.id,
    sys_user_id: 1,
  })
  const doc = await call(page, '/data/q4_test_document', {
    name,
    amount_cents: 12800,
    description: '紧凑布局审批验收',
  })
  await call(page, '/d/actions', {
    action: 'submit',
    table: 'q4_test_document',
    id: doc.id,
    version: 1,
  })
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await page.getByRole('link', { name: 'XH-SKY 首页', exact: true }).click()
    await page.getByRole('button', { name: '刷新待办', exact: true }).click()
    const inbox = await call(page, '/d/inbox?page=1&page_size=10&assigned=false')
    const pendingPage = Math.max(1, Math.ceil(inbox.total / 10))
    if (pendingPage > 1)
      await page
        .locator('.d-inbox-card .arco-pagination-item')
        .filter({ hasText: new RegExp('^' + pendingPage + '$') })
        .click()
    await expect(page.getByRole('button', { name, exact: true })).toBeVisible()
    await capture(page, 'home', width)
    await page.getByRole('button', { name, exact: true }).click()
    await expect(page.locator('.d-audit-modal .d-audit-toolbar')).toBeVisible()
    await capture(page, 'audit', width)
    await page.locator('.d-audit-modal').getByRole('button', { name: '关闭', exact: true }).click()
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await menu(page, 'sys_table')
    await expect(page.locator('.list-grid .ag-row')).toHaveCount(20)
    await capture(page, 'list', width)
    await page.getByRole('button', { name: '配置', exact: true }).click()
    await expect(page.locator('.view-switch-list')).toBeVisible()
    await capture(page, 'view', width)
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
    await expect(page.locator('.reference-search tbody tr').first()).toBeVisible()
    await capture(page, 'reference', width)
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '取消', exact: true })
      .click()
    await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
    await expect(page.locator('.object-modal .object-field').first()).toBeVisible()
    const cols = await page
      .locator('.object-modal .group-fields')
      .first()
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    expect(cols).toBe(width === 1440 ? 4 : 1)
    // Blank cells and managed action buttons have no label/control pair.
    const misaligned = await page
      .locator('.object-modal .object-field:has(> .field-value)')
      .evaluateAll((fields) =>
        fields.flatMap((field) => {
          const label = field.querySelector(':scope > span')!.getBoundingClientRect()
          const control = field.querySelector('.field-value')!.getBoundingClientRect()
          const mobile = innerWidth <= 700
          const invalid = mobile
            ? Math.abs(label.bottom - control.top) > 1 || Math.abs(label.width - control.width) > 1
            : Math.abs(label.top - control.top) > 1 || Math.abs(label.height - control.height) > 1
          return invalid
            ? [
                {
                  label: field.textContent,
                  labelHeight: label.height,
                  controlHeight: control.height,
                },
              ]
            : []
        }),
      )
    expect(misaligned).toEqual([])
    // Original AK box: no separate code-entry button.
    await expect(page.getByRole('combobox', { name: '类别', exact: true })).toBeVisible()
    await expect(
      page.getByRole('button', { name: '类别选择引用', exact: true }).locator('svg'),
    ).toBeVisible()
    await capture(page, 'object', width)
    await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
    await menu(page, 'sys_param')
    await expect(page.getByRole('heading', { name: '系统参数', exact: true })).toBeVisible()
    await capture(page, 'settings', width)
    if (width === 390) await page.getByRole('button', { name: '展开菜单', exact: true }).click()
    await capture(page, 'menu', width)
    if (width === 390) await page.getByRole('button', { name: '关闭菜单', exact: true }).click()
  }
  await page.setViewportSize({ width: 1257, height: 1246 })
  await menu(page, 'sys_table')
  const headings = page.locator('[data-menu-group]')
  const names = (await headings.allTextContents()).map((name) => name.trim())
  expect(new Set(names).size).toBe(names.length)
  expect(names).toContain('元数据层')
  expect(names.filter((name) => name === '其他相关')).toHaveLength(1)
  expect(names.some((name) => name.includes(' / '))).toBe(false)
  const navigationColors = await page
    .locator('.shell-group > .arco-menu-inline-header, .module-nav button.active')
    .evaluateAll((elements) => {
      const luminance = (color: string) => {
        const rgb = color
          .match(/[\d.]+/g)!
          .slice(0, 3)
          .map(Number)
          .map((value) => {
            const channel = value / 255
            return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4
          })
        return rgb[0]! * 0.2126 + rgb[1]! * 0.7152 + rgb[2]! * 0.0722
      }
      return elements.map((element) => {
        const style = getComputedStyle(element)
        const foreground = luminance(style.color)
        const background = luminance(style.backgroundColor)
        return {
          background: style.backgroundColor,
          contrast:
            (Math.max(foreground, background) + 0.05) / (Math.min(foreground, background) + 0.05),
        }
      })
    })
  expect(navigationColors.length).toBeGreaterThan(1)
  for (const color of navigationColors) {
    expect(color.background).not.toBe('rgba(0, 0, 0, 0)')
    expect(color.contrast).toBeGreaterThanOrEqual(4.5)
  }
  for (const heading of await headings.all()) await expect(heading).toBeInViewport()
  await expect(page.locator('aside')).not.toContainText('框架配置示例')
  await expect(page.locator('aside')).not.toContainText('演示定义')
  await expect(page.locator('.query-card')).toBeInViewport()
  await expect(page.locator('.template-toolbar')).toBeInViewport()
  await expect(page.locator('.list-grid .ag-row')).toHaveCount(20)
  for (const row of await page.locator('.list-grid .ag-row').all()) {
    expect((await row.boundingBox())!.y).toBeGreaterThanOrEqual(0)
    expect((await row.boundingBox())!.y + (await row.boundingBox())!.height).toBeLessThanOrEqual(
      1246,
    )
  }
  await expect(page.locator('.table-footer')).toBeInViewport({ ratio: 1 })
  const measurements = await page.evaluate(() => {
    const rect = (selector: string) => {
      const r = document.querySelector(selector)!.getBoundingClientRect()
      return { top: r.top, bottom: r.bottom, height: r.height }
    }
    return {
      row: rect('.ag-row'),
      header: rect('.ag-header'),
      footer: rect('.table-footer'),
      query: rect('.query-card'),
      topbar: rect('.topbar'),
    }
  })
  expect(measurements.row.height).toBe(26)
  expect(measurements.header.height).toBe(29) // AG Grid includes its 1px border.
  writeFileSync(`${verify}/U-density-metrics.json`, JSON.stringify(measurements, null, 2))
  await capture(page, 'list', 1257)
  const first = headings.first()
  const second = headings.nth(1)
  await second.click()
  await expect(page.locator('aside [data-table="sys_table"]')).toBeHidden()
  await page.reload()
  await expect(second).toBeVisible()
  await expect(page.locator('aside [data-table="sys_table"]')).toBeHidden()
  await first.click()
  await expect(page.locator('aside [data-table="sys_table"]')).toBeVisible()
  await first.click()
  await page.reload()
  await expect(first).toBeVisible()
  await expect(page.locator('aside [data-table="sys_table"]')).toBeHidden()
  // A collapsed group containing the current page keeps the same solid band
  // as other collapsed groups; Arco's selected header must not fade it out.
  const collapsedBackgrounds = await page
    .locator('.shell-group:not(.shell-group-open) > .arco-menu-inline-header')
    .evaluateAll((elements) => elements.map((element) => getComputedStyle(element).backgroundColor))
  expect(collapsedBackgrounds.length).toBeGreaterThan(1)
  expect(new Set(collapsedBackgrounds).size).toBe(1)
  // A saved category key opens its group (其他相关 is one category, 150099, since 2026-11-14).
  await page.evaluate(() =>
    sessionStorage.setItem(
      'xhsky-b-expanded:1:1',
      JSON.stringify({ open: ['1-150099'], favoriteDefault: 'Y' }),
    ),
  )
  await page.reload()
  await expect(page.locator('aside [data-table="sys_option"]')).toBeVisible()
  await expect(page.locator('aside [data-table="sys_dw_tools"]')).toBeVisible()
  for (const button of await page.locator('.module-nav button').all()) {
    await button.click()
    const labels = (await page.locator('[data-menu-group]').allTextContents()).map((label) =>
      label.trim(),
    )
    expect(new Set(labels).size).toBe(labels.length)
  }
  expect(errors).toEqual([])
})
