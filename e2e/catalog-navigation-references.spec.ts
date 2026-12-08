import { publishConfigurationChange } from './meta-publish'
import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-b'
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
async function menu(page: Page, label: string) {
  await revealMenu(page, label)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: new RegExp('^▤?' + label + '$') })
    .click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
async function capture(page: Page, name: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    if (name === 'navigation' && width === 390)
      await page.getByRole('button', { name: '展开菜单', exact: true }).click()
    if (name === 'dynamic-reference' && width === 390) {
      const next = page.locator('.arco-modal:visible .reference-picker .arco-pagination-item-next')
      await expect(next).toBeVisible()
      await expect
        .poll(async () => {
          const bounds = await next.boundingBox()
          return bounds!.x + bounds!.width
        })
        .toBeLessThanOrEqual(width)
    }
    await page.screenshot({
      path: `${verify}/B-R3-${name}-${width}.png`,
      animations: 'disabled',
      fullPage: name === 'navigation',
    })
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    if (name === 'navigation' && width === 390)
      await page.getByRole('button', { name: '关闭菜单', exact: true }).click()
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}

test('B R3 模块排序、折叠混排、空分类与展开记忆', async ({ page }) => {
  await login(page)
  const modules = await page.locator('.module-nav button').allTextContents()
  expect(modules).not.toContain('智能办公')
  expect(modules).not.toContain('报表中心')
  const navigation = await call(page, 'GET', '/menu')
  expect(navigation.some((item: { table: string }) => item.table === 'crm_account')).toBe(true)
  expect(navigation.some((item: { subsystem: string }) => item.subsystem === '报表分析')).toBe(true)
  for (const [table, ids] of [
    ['sys_subsystem', [2, 4, 140009]],
    ['sys_tablecategory', [140008]],
    ['sys_accordion', [110011]],
  ] as const) {
    for (const id of ids) {
      const response = await page.request.get(`/api/data/${table}/${id}`)
      expect(response.status()).toBe(404)
    }
  }
  const original = await call(page, 'GET', '/data/sys_subsystem/1')
  const table = await call(page, 'GET', '/data/sys_table/10010')
  const accordion = await call(page, 'POST', '/data/sys_accordion', {
    name: 'B R3 导航分组',
    sys_tablecategory_id: 100,
    orderno: '1',
  })
  const emptyAccordion = await call(page, 'POST', '/data/sys_accordion', {
    name: 'B R3 空分类',
    sys_tablecategory_id: 100,
    orderno: '2',
  })
  try {
    await call(page, 'PATCH', '/data/sys_table/10010', {
      sys_accordion_id: accordion.id,
    })
    await call(page, 'PATCH', '/data/sys_subsystem/1', {
      name: 'B R3 系统管理',
      orderno: 99,
    })
    // login() already opened the 表 list and stored the menu expansion; the new accordion
    // is not part of that memory, so start from the default (expanded) state.
    await page.evaluate(() => sessionStorage.clear())
    await page.reload()
    await expect(page.locator('.module-nav button').last()).toHaveText('B R3 系统管理')
    await page.getByRole('button', { name: 'B R3 系统管理', exact: true }).click()
    const title = page.locator('.arco-menu-inline-header').filter({ hasText: 'B R3 导航分组' })
    await expect(title).toBeVisible()
    await expect(
      page
        .locator('aside')
        .getByRole('menuitem')
        .filter({ hasText: /^▤?表$/ }),
    ).toBeVisible()
    await expect(page.locator('aside').getByText('暂无可用菜单', { exact: true })).toBeVisible()
    await title.click()
    await page.reload()
    // H2: a reload lands on the first module's configured target; the expansion
    // memory is per module, so return to the module under test.
    await page.getByRole('button', { name: 'B R3 系统管理', exact: true }).click()
    await expect(title).toBeVisible()
    await expect(
      page
        .locator('aside')
        .getByRole('menuitem')
        .filter({ hasText: /^▤?表$/ }),
    ).toBeHidden()
    await page.locator('.arco-menu-inline-header').filter({ hasText: 'B R3 导航分组' }).click()
    await capture(page, 'navigation')
  } finally {
    await call(page, 'PATCH', '/data/sys_subsystem/1', {
      name: original.name,
      orderno: original.orderno,
    })
    await call(page, 'PATCH', '/data/sys_table/10010', {
      sys_accordion_id: table.sys_accordion_id ?? null,
    })
    await call(page, 'DELETE', `/data/sys_accordion/${emptyAccordion.id}`)
    await call(page, 'DELETE', `/data/sys_accordion/${accordion.id}`)
  }
})

test('B R3 引用AK输入、动态选择与取消保留', async ({ page }) => {
  await login(page)
  await menu(page, '字段访问级别设置')
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  const object = page.locator('.object-modal:visible')
  // Original AK box (DynamicQuery): typing suggests AK + description; ↓ fills, Enter picks.
  const table = object.getByRole('combobox', { name: '表', exact: true })
  await table.fill('SYS_TABL')
  const suggest = object.getByRole('listbox', { name: '表提示', exact: true })
  await expect(
    suggest
      .getByRole('option')
      .filter({ hasText: /^SYS_TABLE\b/ })
      .first(),
  ).toBeVisible()
  await table.press('ArrowDown')
  await expect(table).not.toHaveValue('SYS_TABL')
  await table.fill('SYS_TABLE')
  await table.press('Enter')
  await expect(table).toHaveValue('SYS_TABLE')
  await expect(suggest).toHaveCount(0)
  await object.getByRole('button', { name: '字段选择引用', exact: true }).click()
  const picker = page.locator('.arco-modal:visible').last()
  await expect(picker.locator('.reference-picker')).toBeVisible()
  await expect(picker.getByText('暂无数据')).toHaveCount(0)
  const refs = await call(
    page,
    'GET',
    '/references/18033?source_table=sys_columnsgrade&source_field=sys_column_id&record=' +
      encodeURIComponent('{"sys_table_id":10010}'),
  )
  expect(refs.length).toBeGreaterThan(10)
  await capture(page, 'dynamic-reference')
  await picker.getByRole('button', { name: '取消', exact: true }).click()
  await expect(table).toHaveValue('SYS_TABLE')
  // Typed text that is no exact AK is refused when the box is left.
  await table.fill('不存在的编码')
  await table.press('Enter')
  await expect(
    object.getByText('表“不存在的编码”不存在、不唯一或不在允许范围内', { exact: true }),
  ).toBeVisible()
  await capture(page, 'ak-validation')
})

test('B R3 布局绑定、个人优先与对象两列查看', async ({ page }) => {
  await login(page)
  const target = await call(page, 'GET', '/data/sys_table/10010')
  const initial = await call(page, 'GET', '/b/layouts/sys_table')
  const meta = await call(page, 'GET', '/meta/sys_table')
  const list = await call(page, 'POST', '/data/sys_listuiconf', {
    name: 'B_R3_E2E_LIST',
    liststyle: 'TABLE',
    morestyle: 'NONE',
    columncount: 2,
    columnlengths: '100',
    pagesize: 20,
  })
  const object = await call(page, 'POST', '/data/sys_objuiconf', {
    name: 'B_R3_E2E_OBJ',
    cols: 2,
    defaultaction: 'VIEW',
    tableparamname: 'table',
    pkparamname: 'id',
  })
  try {
    await call(page, 'PATCH', '/data/sys_table/10010', {
      sys_objuiconf_id: object.id,
    })
    const system = meta.layouts.find((l: { id: number }) => l.id > 0)
    await call(page, 'PUT', '/b/layouts/sys_table', {
      default_layout: system.id,
      list_ui_id: list.id,
      revision: initial.revision,
    })
    await call(page, 'POST', '/views/sys_table', {
      default_id: meta.layouts[0].id,
    })
    await page.reload()
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await openTables(page)
    await expect(page.getByRole('combobox', { name: '每页行数' })).toHaveValue('20')
    const changed = await call(page, 'GET', '/meta/sys_table')
    expect(changed.default_source).toBe('personal')
    expect(changed.default_layout).toBe(meta.layouts[0].id)
    await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
    const dialog = page.locator('.object-modal:visible')
    await expect(dialog.getByRole('heading', { name: '查看表', exact: true })).toBeVisible()
    await expect(dialog.getByRole('button', { name: '进入编辑', exact: true })).toBeVisible()
    await expect(
      dialog.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
    ).toHaveCount(0)
    const columns = await dialog
      .locator('.group-fields')
      .first()
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    expect(columns).toBe(2)
    await capture(page, 'object-layout')
    await dialog.getByRole('button', { name: '布局优先级设置', exact: true }).click()
    await expect(
      page.getByText(
        '当前选择 → 个人默认 → 系统默认 → 首个可用系统视图。显示配置只提供版式，不改变字段权限和数据范围。',
      ),
    ).toBeVisible()
    const settings = page.locator('.arco-modal').filter({
      has: page.locator('.arco-modal-title').filter({ hasText: '布局优先级设置' }),
    })
    await expect(settings.getByLabel('列表显示配置', { exact: true })).toContainText(
      'B_R3_E2E_LIST',
    )
    await capture(page, 'layout-priority')
    await settings.getByRole('button', { name: '发布布局设置', exact: true }).click()
    await expect(settings).toBeHidden()
    const published = await call(page, 'GET', '/b/layouts/sys_table')
    expect(published.list_ui_id).toBe(list.id)
    expect(published.revision).toBe(initial.revision + 2)
  } finally {
    const latest = await call(page, 'GET', '/b/layouts/sys_table')
    await call(page, 'PUT', '/b/layouts/sys_table', {
      ...initial,
      revision: latest.revision,
    })
    await call(page, 'POST', '/views/sys_table', {
      default_id: meta.default_layout,
    })
    await call(page, 'PATCH', '/data/sys_table/10010', {
      sys_objuiconf_id: target.sys_objuiconf_id ?? null,
    })
    await call(page, 'DELETE', `/data/sys_listuiconf/${list.id}`)
    await call(page, 'DELETE', `/data/sys_objuiconf/${object.id}`)
  }
})

test('B R3 系统命令下载与会话信息', async ({ page }) => {
  await login(page)
  await menu(page, '系统命令')
  await page
    .locator('.b-command-list')
    .getByRole('button', { name: '导出数据结构', exact: true })
    .click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: '下载已发布元数据快照' }).click()
  expect((await download).suggestedFilename()).toBe('xhsky-published-metadata.json')
  await page
    .locator('.arco-modal:visible')
    .last()
    .getByRole('button', { name: '关闭', exact: true })
    .click()
  const snapshot = await call(page, 'GET', '/b/commands/EXPORT_SCHEMA')
  expect(snapshot.format).toBe('xhsky-published-layout-v1')
  expect(snapshot.tables).toEqual(
    expect.arrayContaining([expect.objectContaining({ name: 'sys_accordion' })]),
  )
  const dialog = page.locator('.arco-modal:visible').last()
  await page
    .locator('.b-command-list')
    .getByRole('button', { name: '登录用户信息', exact: true })
    .click()
  await expect(dialog.getByText('admin', { exact: true })).toBeVisible()
  await capture(page, 'sessions-command')
})
