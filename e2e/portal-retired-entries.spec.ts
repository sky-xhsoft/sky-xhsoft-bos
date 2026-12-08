import { publishConfigurationChange } from './meta-publish'
import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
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
}
async function call(page: Page, method: string, path: string, data?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBe(true)
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function sidebar(page: Page) {
  const mobile = page.getByRole('button', { name: '展开菜单', exact: true })
  if (
    (await mobile.isVisible()) &&
    !(await page.getByRole('button', { name: '关闭菜单', exact: true }).isVisible())
  )
    await mobile.click()
}
async function menu(page: Page, table: string, label: string) {
  await sidebar(page)
  await revealMenu(page, table)
  await page.locator(`aside.sidebar [data-table="${table}"]`).click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
async function capture(page: Page, name: string, width: number) {
  if (name === 'module-link') await page.evaluate(() => window.scrollTo(0, 0))
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
  await page.screenshot({ path: `${verify}/F-${name}-${width}.png`, animations: 'disabled' })
}

test('Q4b6 独立长文本退役，证书和下载入口保留 1440 / 390', async ({ page }) => {
  await login(page)
  const csrf = (await (await page.request.get('/api/me')).json()).csrf
  for (const [method, path] of [
    ['GET', '/f/clobs'],
    ['GET', '/f/clobs/sources'],
    ['GET', '/f/clobs/binding'],
    ['POST', '/f/clobs/binding'],
    ['GET', '/f/clobs/1'],
    ['GET', '/f/clobs/1/download'],
  ]) {
    const response = await page.request.fetch('/api' + path, {
      method,
      headers: { 'X-XHSKY-CSRF': csrf },
    })
    expect(response.status()).toBe(404)
  }
  const entries = await call(page, 'GET', '/menu')
  expect(entries.some((entry: { table: string }) => entry.table === 'f_clobs')).toBe(false)
  expect(entries.some((entry: { table: string }) => entry.table === 'sys_dw_tools')).toBe(true)
  expect((await call(page, 'GET', '/f/certificate')).status).toBe('not_connected')
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await menu(page, 'sys_dw_tools', '下载工具')
    await expect(page.locator('aside.sidebar [data-table="f_clobs"]')).toHaveCount(0)
    await capture(page, 'clob-retired-tools', width)
  }
})

test('Q4b7 月份/日历及CLI退役，日期维度不再暴露 1440 / 390', async ({ page }) => {
  await login(page)
  const me = await (await page.request.get('/api/me')).json()
  for (const table of ['t_month', 't_day']) {
    for (const path of [`/meta/${table}`, `/data/${table}`, `/data/${table}/1`])
      expect((await page.request.get('/api' + path)).status()).toBe(404)
    expect(
      (
        await page.request.post(`/api/data/${table}`, {
          headers: { 'X-XHSKY-CSRF': me.csrf },
          data: {},
        })
      ).status(),
    ).toBe(404)
  }
  const result = spawnSync(
    process.env.XHSKY_BIN ?? fileURLToPath(new URL('../bin/xh-sky-e2e', import.meta.url)),
    ['calendar'],
    {
      cwd: fileURLToPath(new URL('../server', import.meta.url)),
      env: { ...process.env, DATABASE_URL: process.env.E2E_DATABASE_URL },
      encoding: 'utf8',
    },
  )
  expect(result.status).not.toBe(0)
  expect(result.stderr).toContain('usage: xh-sky')
  expect(result.stderr).not.toContain('|calendar')
  const entries = await call(page, 'GET', '/menu')
  expect(entries.some((e: { table: string }) => ['t_month', 't_day'].includes(e.table))).toBe(false)
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await menu(page, 'sys_listuiconf', '列表显示配置')
    await expect(
      page.locator('aside.sidebar [data-table="t_month"], aside.sidebar [data-table="t_day"]'),
    ).toHaveCount(0)
    await capture(page, 'calendar-retired', width)
  }
})

test('F008 模块显示标题、图标和已授权入口连接 1440 / 390', async ({ page }) => {
  await login(page)
  const original = await call(page, 'GET', '/data/sys_subsystem/1')
  try {
    await call(page, 'PATCH', '/data/sys_subsystem/1', {
      mdisp: 'F模块显示标题',
      pico: '/assets/f-download.svg',
      mlink: 'table:sys_dw_tools',
    })
    await page.reload()
    const module = page.getByRole('button', { name: 'F模块显示标题', exact: true })
    await expect(module).toBeVisible()
    await expect(module.locator('img')).toHaveAttribute('src', '/assets/f-download.svg')
    await module.click()
    await expect(page.getByRole('heading', { name: '下载工具', exact: true })).toBeVisible()
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 })
      await menu(page, 'sys_objuiconf', '对象显示配置')
      await module.click()
      await expect(page.getByRole('heading', { name: '下载工具', exact: true })).toBeVisible()
      await capture(page, 'module-link', width)
    }
  } finally {
    await call(page, 'PATCH', '/data/sys_subsystem/1', {
      mdisp: original.mdisp ?? '',
      pico: original.pico ?? '',
      mlink: original.mlink ?? '',
    })
  }
})

test('F020 表和动作混排、优先级、空分类和两种展开记忆 1440 / 390', async ({ page }) => {
  await login(page)
  const original = await call(page, 'GET', '/data/sys_table/10010')
  const options = await call(page, 'GET', '/c/me/options')
  const group = await call(page, 'POST', '/data/sys_accordion', {
    name: 'F混排分类',
    sys_tablecategory_id: 100,
    orderno: '1',
  })
  const category = await call(page, 'POST', '/data/sys_tablecategory', {
    name: 'F空表类别',
    sys_subsystem_id: 1,
  })
  const empty = await call(page, 'POST', '/data/sys_accordion', {
    name: 'F空折叠分类',
    sys_tablecategory_id: category.id,
    orderno: '1',
  })
  const action = await call(page, 'POST', '/data/sys_action', {
    name: 'F020_browser',
    description: 'F混排动作',
    displaytype: 'accord',
    sys_table_id: 10010,
    sys_accordion_id: group.id,
    priority: 5,
    actiontype: 'sp',
    scripts: 'q4_contact_effect_0',
    saveobj: 'none',
    comments: '确认F混排动作',
  })
  try {
    await call(page, 'PATCH', '/data/sys_table/10010', { sys_accordion_id: group.id, orderno: 20 })
    for (const tree of ['N', 'Y']) {
      const current = await call(page, 'GET', '/c/me/options')
      await call(page, 'PATCH', '/c/me/options', {
        version: current.version,
        values: { ...current.values, ISTREE: tree },
      })
      await page.reload()
      const header =
        tree === 'Y'
          ? page.locator('aside summary').filter({ hasText: /^F混排分类$/ })
          : page.locator('.arco-menu-inline-header').filter({ hasText: /^F混排分类$/ })
      const leaf = page.locator(`aside [data-table="f_action_${action.id}"]`)
      await expect(header).toBeVisible()
      // A collapsed category from the prior presentation remains collapsed.
      if (!(await leaf.isVisible())) await header.click()
      await expect(leaf).toBeVisible()
      const container = header.locator('..')
      const entries = container.locator('[data-table]')
      await expect(entries).toHaveCount(2)
      await expect(entries.nth(0)).toHaveAttribute('data-table', `f_action_${action.id}`)
      await expect(entries.nth(1)).toHaveAttribute('data-table', 'sys_table')
      const emptyGroup = page.locator(`[data-menu-group="1-${category.id}"]`)
      await expect(emptyGroup).toBeVisible()
      await expect(emptyGroup).toHaveText('F空表类别')
      await emptyGroup.click()
      await expect(page.locator('aside').getByText('F空折叠分类', { exact: true })).toBeVisible()
      await page.locator('[data-menu-group="1-100"]').click()
      await header.click()
      await expect(leaf).toBeHidden()
      await page.reload()
      await expect(leaf).toBeHidden()
      await header.click()
      await expect(leaf).toBeVisible()
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 1000 })
        await sidebar(page)
        await leaf.scrollIntoViewIfNeeded()
        await capture(page, tree === 'Y' ? 'menu-tree' : 'menu-mixed', width)
        await emptyGroup.click()
        // Compact menus fit on a portrait screen. Retain the scrolling assertion
        // in a short viewport where scrolling is actually required.
        if (tree === 'Y' && width === 390) await page.setViewportSize({ width, height: 240 })
        const emptyHeader = page.locator('aside').getByText('F空折叠分类', { exact: true })
        await emptyHeader.scrollIntoViewIfNeeded()
        const emptyBounds = await emptyHeader.boundingBox()
        expect(emptyBounds!.y).toBeGreaterThanOrEqual(0)
        expect(emptyBounds!.y + emptyBounds!.height).toBeLessThanOrEqual(1000)
        if (tree === 'Y' && width === 390) {
          await expect(page.locator('.f-tree-menu')).toBeVisible()
          expect(
            await page.locator('.f-tree-menu').evaluate((node) => node.scrollTop),
          ).toBeGreaterThan(0)
        }
        await capture(page, tree === 'Y' ? 'menu-tree-empty' : 'menu-empty', width)
        if (tree === 'Y' && width === 390) await page.setViewportSize({ width, height: 1000 })
        await page.locator('[data-menu-group="1-100"]').click()
        if (width === 390) await page.getByRole('button', { name: '关闭菜单', exact: true }).click()
      }
      await page.setViewportSize({ width: 1440, height: 1000 })
      let executed = 0
      const count = (request: { url: () => string }) => {
        if (request.url().includes(`/actions/sys_table/${action.id}/execute`)) executed++
      }
      page.on('request', count)
      await leaf.click()
      await page
        .locator('.arco-modal:visible')
        .last()
        .getByRole('button', { name: '取消', exact: true })
        .click()
      expect(executed).toBe(0)
      await leaf.click()
      await page
        .locator('.arco-modal:visible')
        .last()
        .getByRole('button', { name: '确定', exact: true })
        .click()
      await expect(page.locator('.f-menu-action-modal:visible')).toContainText('已检查联系人')
      expect(executed).toBe(1)
      await page
        .locator('.f-menu-action-modal:visible')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      page.off('request', count)
    }
  } finally {
    const current = await call(page, 'GET', '/c/me/options')
    await call(page, 'PATCH', '/c/me/options', { version: current.version, values: options.values })
    await call(page, 'PATCH', '/data/sys_table/10010', {
      sys_accordion_id: original.sys_accordion_id ?? null,
      orderno: original.orderno ?? null,
    })
    await call(page, 'DELETE', `/data/sys_action/${action.id}`)
    await call(page, 'DELETE', `/data/sys_accordion/${group.id}`)
    await call(page, 'DELETE', `/data/sys_accordion/${empty.id}`)
    await call(page, 'DELETE', `/data/sys_tablecategory/${category.id}`)
  }
})

test('F048 系统设置原动作位置、证书只读页和未接入提示 1440 / 390', async ({ page }) => {
  await login(page)
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await sidebar(page)
    await revealMenu(page, 'f_action_160048')
    const action = page.locator('aside [data-table="f_action_160048"]')
    await expect(action).toContainText('客户证书查看')
    await action.click()
    const modal = page.locator('.f-menu-action-modal:visible')
    await expect(modal).toContainText('未接入原客户授权服务')
    await expect(modal).toContainText('未接入授权服务')
    await expect(modal).toContainText('证书序号')
    await expect(modal.getByRole('textbox')).toHaveCount(0)
    await expect(modal.getByRole('button', { name: /保存|刷新|执行/ })).toHaveCount(0)
    await capture(page, 'certificate', width)
    await modal.getByRole('button', { name: '关闭', exact: true }).click()
  }
})
