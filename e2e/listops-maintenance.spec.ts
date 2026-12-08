import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-a'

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
  const response = await page.request.get('/api/me')
  return (await response.json()).csrf as string
}
async function menu(page: Page, label: string) {
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, label)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: `▤${label}` })
    .click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
  await expect(page.locator('.selection-note')).toContainText('共')
}
async function capture(page: Page, name: string, width: number) {
  await page.screenshot({
    path: `${verify}/A-${name}-${width}.png`,
    fullPage: !(await page.locator('.arco-modal:visible').count()),
    animations: 'disabled',
  })
}
function field(page: Page, label: string) {
  return page.locator('.object-modal .object-field').filter({
    has: page
      .locator(':scope > span')
      .filter({ hasText: new RegExp('^' + label + '(?: \\*)?(?:只读)?$') }),
  })
}

for (const width of [1440, 390]) {
  test(`A01 维护入口、原查询顺序与配置表单 ${width}`, async ({ page }) => {
    await login(page)
    await page.setViewportSize({ width, height: 1000 })
    for (const label of ['列表数据配置', '列表显示配置', '对象显示配置', '下载工具']) {
      await menu(page, label)
      if (label === '下载工具') {
        await expect(page.locator('.query-field')).toHaveCount(0)
        await expect(page.locator('.selection-note')).toHaveText('共 0 条')
        await capture(page, 'tools-empty', width)
      } else if (label === '列表显示配置') {
        await expect(page.locator('.query-field > span')).toHaveText(['名称', '描述', '可用'])
        await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
        await expect(page.getByRole('heading', { name: '新增列表显示配置' })).toBeVisible()
        await expect(field(page, '显示风格')).toBeVisible()
        await expect(field(page, '每页行数')).toBeVisible()
        await capture(page, 'list-ui-form', width)
        await page
          .locator('.object-modal .object-toolbar')
          .getByRole('button', { name: '关闭', exact: true })
          .click()
      } else if (label === '列表数据配置') {
        await expect(page.locator('.query-field > span')).toHaveText(['名称', '表描述', '可用'])
        if (width === 390) {
          const box = await page
            .locator('.query-field')
            .filter({ hasText: '名称' })
            .getByRole('textbox')
            .first()
            .boundingBox()
          expect(box?.width).toBeGreaterThan(120)
        }
        await capture(page, 'list-data', width)
      } else if (label === '对象显示配置') {
        await expect(page.locator('.query-field > span')).toHaveText(['名称', '描述', '可用'])
        await capture(page, 'object-ui', width)
      }
    }
  })
}

test('A02 当前页10 / 选中2 / 结果集23与选择重置，过滤和权限由服务端复核', async ({ page }) => {
  const csrf = await login(page)
  const headers = { 'X-XHSKY-CSRF': csrf }
  const ids: number[] = []
  try {
    for (let i = 0; i < 23; i++) {
      const response = await page.request.post('/api/data/sys_dw_tools', {
        headers,
        data: {
          name: `A-E2E-${i.toString().padStart(2, '0')}`,
          sys_dw_link: 'file:///archived-tool',
        },
      })
      expect(response.status()).toBe(201)
      ids.push((await response.json()).id)
    }
    const filter = JSON.stringify({ name: 'A-E2E-' })
    for (const [scope, members, count] of [
      ['page', ids.slice(0, 10), 10],
      ['selected', ids.slice(0, 2), 2],
      ['result', [], 23],
    ] as const) {
      const params = new URLSearchParams({ scope, filter })
      if (members.length) params.set('ids', members.join(','))
      const response = await page.request.get(`/api/a/lists/sys_dw_tools/scope?${params}`)
      expect(response.status()).toBe(200)
      const data = await response.json()
      expect(data.count).toBe(count)
      expect(data.ids).toHaveLength(count)
      if (members.length) expect(data.ids).toEqual(members.map(String))
    }
    const denied = await page.request.get(
      `/api/a/lists/sys_dw_tools/scope?scope=selected&ids=${ids[0]}&filter=${encodeURIComponent('{"name":"missing"}')}`,
    )
    expect(denied.status()).toBe(422)
    await menu(page, '下载工具')
    await expect(page.locator('.selection-note')).toHaveText('共 23 条')
    await page.locator('.ag-row .ag-selection-checkbox').first().click()
    await expect(page.locator('.selected-count')).toHaveText('已选 1 条')
    await page.getByRole('button', { name: '下页', exact: true }).click()
    await expect(page.getByTestId('page-range')).toContainText('第 21–23 条，共 23 条')
    await expect(page.locator('.selection-note')).toHaveText('共 23 条')
    await page.locator('.ag-row .ag-selection-checkbox').first().click()
    await menu(page, '对象显示配置')
    await expect(page.locator('.selected-count')).toHaveText('已选 0 条')
  } finally {
    for (const id of ids) {
      const response = await page.request.delete(`/api/data/sys_dw_tools/${id}`, {
        headers,
      })
      expect(response.status()).toBe(200)
    }
  }
})

test('A01 配置保存校验、原子拒绝、审计与A02请求期间输入不改变已应用条件', async ({ page }) => {
  const csrf = await login(page)
  const headers = { 'X-XHSKY-CSRF': csrf }
  const response = await page.request.post('/api/data/sys_listuiconf', {
    headers,
    data: {
      name: 'A-E2E-配置',
      liststyle: 'TABLE',
      morestyle: 'NONE',
      columncount: 2,
      pagesize: 10,
      columnlengths: '100',
    },
  })
  expect(response.status()).toBe(201)
  const id = (await response.json()).id as number
  try {
    await menu(page, '列表显示配置')
    await page.getByRole('textbox', { name: '名称', exact: true }).fill('A-E2E-配置')
    await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
      /arco-btn-loading/,
    )
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await expect(page.getByTestId('current-filter')).toContainText('A-E2E-配置')
    await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
    await expect(field(page, '每页行数').locator('input')).toHaveValue('10')
    await field(page, '每页行数').locator('input').fill('0')
    await page.locator('.object-modal').getByRole('button', { name: '保存', exact: true }).click()
    await expect(page.locator('.object-modal .error-alert')).toContainText(
      '每页行数须为1至999的整数',
    )
    await expect(field(page, '每页行数').locator('input')).toHaveValue('0')
    const stored = await page.request.get(`/api/data/sys_listuiconf/${id}`)
    expect((await stored.json()).pagesize).toBe(10)
    await field(page, '每页行数').locator('input').fill('20')
    await page.locator('.object-modal').getByRole('button', { name: '保存', exact: true }).click()
    await expect(
      page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效', { exact: true }),
    ).toBeVisible()
    await page
      .locator('.object-modal .object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()

    let release!: () => void
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    await page.route('**/api/data/sys_listuiconf?*', async (route) => {
      await gate
      await route.continue()
    })
    await page.getByRole('textbox', { name: '名称', exact: true }).fill('A-E2E-配置')
    const waiting = page.waitForRequest((request) =>
      request.url().includes('/api/data/sys_listuiconf?'),
    )
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await waiting
    await page.getByRole('textbox', { name: '名称', exact: true }).fill('尚未查找的条件')
    release()
    await expect(page.getByTestId('current-filter')).toContainText('(名称 包含 A-E2E-配置)')
    await expect(page.getByTestId('current-filter')).not.toContainText('尚未查找的条件')
    await page.unroute('**/api/data/sys_listuiconf?*')
  } finally {
    const removed = await page.request.delete(`/api/data/sys_listuiconf/${id}`, {
      headers,
    })
    expect(removed.status()).toBe(200)
  }
})
