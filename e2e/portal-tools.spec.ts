import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-f'

async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await openTables(page)
  await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
  return (await (await page.request.get('/api/me')).json()).csrf as string
}
async function tools(page: Page) {
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, 'sys_dw_tools')
  await page.locator('aside.sidebar [data-table="sys_dw_tools"]').click()
  await expect(page.getByRole('heading', { name: '下载工具', exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: '可用下载工具' })).toHaveAttribute(
    'aria-busy',
    'false',
  )
}

test('F030 名称、链接、图标、启停和新窗口打开 1440 / 390', async ({ page, context }) => {
  const csrf = await login(page)
  const ids: number[] = []
  const headers = { 'X-XHSKY-CSRF': csrf }
  async function create(name: string, sys_dw_link: string, sys_dw_img = '') {
    const response = await page.request.post('/api/data/sys_dw_tools', {
      headers,
      data: { name, sys_dw_link, sys_dw_img },
    })
    expect(response.status()).toBe(201)
    const row = await response.json()
    ids.push(row.id)
    return row.id as number
  }
  try {
    await create('F 本机工具', '/assets/f-test-open.html', '/assets/f-download.svg')
    const disabled = await create('F 已停用工具', '/assets/disabled.zip')
    const response = await page.request.patch('/api/data/sys_dw_tools/' + disabled, {
      headers,
      data: { isactive: 'N' },
    })
    expect(response.status()).toBe(200)
    await create('F 危险链接', 'javascript:alert(1)', 'https://invalid.example/icon.svg')
    await create('F 图标缺失', '/assets/f-missing.zip', '/assets/f-missing.svg')
    await context.route('**/assets/f-test-open.html', (route) =>
      route.fulfill({
        contentType: 'text/html; charset=utf-8',
        body: '<title>F 本机工具</title><p>本机工具测试</p>',
      }),
    )
    let externalRequests = 0
    page.on('request', (request) => {
      if (request.url().includes('invalid.example')) externalRequests++
    })
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 })
      await tools(page)
      const panel = page.getByRole('region', { name: '可用下载工具' })
      await expect(panel.locator('li')).toHaveCount(3)
      await expect(panel).not.toContainText('F 已停用工具')
      const link = panel.getByRole('link', { name: 'F 本机工具', exact: true })
      await expect(link).toHaveAttribute('href', '/assets/f-test-open.html')
      await expect(link).toHaveAttribute('target', '_blank')
      await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
      await expect(panel.locator('img')).toHaveCount(1)
      expect(await panel.locator('img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(
        32,
      )
      await expect(panel.getByRole('link', { name: 'F 危险链接' })).toHaveCount(0)
      await expect(panel).toContainText('链接未配置或不可用')
      await expect(panel).toContainText('新窗口打开')
      await panel.scrollIntoViewIfNeeded()
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
        width,
      )
      await page.screenshot({
        path: `${verify}/F-tools-${width}.png`,
        fullPage: false,
        animations: 'disabled',
      })
      const opened = context.waitForEvent('page')
      await link.click()
      const popup = await opened
      await popup.waitForLoadState()
      await expect(popup).toHaveTitle('F 本机工具')
      expect(await popup.evaluate(() => window.opener)).toBeNull()
      await popup.close()
      await panel.getByRole('button', { name: '刷新工具', exact: true }).click()
      await expect(panel.locator('li')).toHaveCount(3)
    }
    expect(externalRequests).toBe(0)
  } finally {
    for (const id of ids) {
      const response = await page.request.delete('/api/data/sys_dw_tools/' + id, { headers })
      expect(response.status()).toBe(200)
    }
  }
})

test('F030 工具分页、错误清空与重试', async ({ page }) => {
  const csrf = await login(page)
  const ids: number[] = []
  const headers = { 'X-XHSKY-CSRF': csrf }
  try {
    for (let i = 0; i < 21; i++) {
      const response = await page.request.post('/api/data/sys_dw_tools', {
        headers,
        data: { name: `F 分页工具 ${i}`, sys_dw_link: `/assets/f-page-${i}.zip` },
      })
      expect(response.status()).toBe(201)
      ids.push((await response.json()).id)
    }
    await tools(page)
    const panel = page.getByRole('region', { name: '可用下载工具' })
    await expect(panel.locator('li')).toHaveCount(20)
    // The configuration list keeps its original pager; tools have their own named controls.
    await expect(page.getByRole('button', { name: '下页', exact: true })).toHaveCount(1)
    await panel.getByRole('button', { name: '下一页工具', exact: true }).click()
    await expect(panel.locator('li')).toHaveCount(1)
    await expect(panel.getByRole('link', { name: 'F 分页工具 20', exact: true })).toBeVisible()
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 })
      await expect(panel.getByRole('button', { name: '上一页工具', exact: true })).toBeEnabled()
      await expect(panel.getByRole('button', { name: '下一页工具', exact: true })).toBeDisabled()
      await panel.scrollIntoViewIfNeeded()
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
        width,
      )
      await page.screenshot({
        path: `${verify}/F-tools-pagination-${width}.png`,
        animations: 'disabled',
      })
    }
    let fail = true
    await page.route('**/api/data/sys_dw_tools?*', async (route) => {
      if (fail && new URL(route.request().url()).searchParams.get('filter') === '{"isactive":"Y"}')
        await route.fulfill({ status: 403, json: { error: 'F 查看权限已撤销' } })
      else await route.continue()
    })
    await panel.getByRole('button', { name: '刷新工具', exact: true }).click()
    await expect(panel).toContainText('F 查看权限已撤销')
    await expect(panel.getByRole('link')).toHaveCount(0)
    fail = false
    await panel.getByRole('button', { name: '刷新工具', exact: true }).click()
    await expect(panel.locator('li')).toHaveCount(20)
    await expect(panel).not.toContainText('F 查看权限已撤销')
  } finally {
    for (const id of ids) {
      const response = await page.request.delete('/api/data/sys_dw_tools/' + id, { headers })
      expect(response.status()).toBe(200)
    }
  }
})
