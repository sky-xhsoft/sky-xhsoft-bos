import { publishMetadata } from './meta-publish'
import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next'
const password = process.env.XHSKY_ADMIN_PASSWORD!
// The list has no separate 列表布局 selector: the current view is the ✓ entry in 配置 → 切换视图.
async function expectCurrentView(page: Page, name: string) {
  await page.getByRole('button', { name: '配置', exact: true }).click()
  const views = page.locator('.view-switch-modal:visible')
  await expect(views.locator('a[aria-current="true"]')).toHaveText(name)
  await views.locator('.arco-modal-close-btn').click()
  await expect(views).toHaveCount(0)
}

async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page.getByRole('textbox', { name: '密码', exact: true }).fill(password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await openTables(page)
  await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
}
async function menu(page: Page, label: string) {
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, label)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: new RegExp('^▤?' + label + '$') })
    .click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
function input(page: Page, label: string) {
  return page
    .locator('.object-modal .object-form label')
    .filter({
      has: page
        .locator(':scope > span')
        .filter({ hasText: new RegExp('^' + label + '(?: \\*)?(?:只读)?$') }),
    })
    .locator('input')
    .first()
}
async function capture(page: Page, name: string, width: number) {
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.screenshot({
    path: `${verify}/R05-${name}-${width}.png`,
    fullPage: !(await page.locator('.arco-modal:visible,.sidebar.opened').count()),
    animations: 'disabled',
  })
}
test('模板功能：视图 / 收藏 / 过滤包含排除 / 多选 / 编辑模式 / 排序分页', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await login(page)
  await page.getByRole('button', { name: '☆ 收藏夹', exact: true }).click()
  await page.getByRole('button', { name: '确认添加', exact: true }).click()
  await expect(page.locator('aside').getByRole('menuitem').filter({ hasText: '☆表' })).toBeVisible()
  // qlc.jsp: clicking a view name switches to it and keeps it as the user's view.
  await page.getByRole('button', { name: '配置', exact: true }).click()
  const dialog = page.locator('.arco-modal:visible').last()
  await expect(dialog.getByText('切换视图', { exact: true })).toBeVisible()
  await dialog.getByRole('link', { name: '分配权限', exact: true }).click()
  await expect(page.getByText('当前视图：分配权限')).toBeVisible()
  await expectCurrentView(page, '分配权限')
  await page.reload()
  // H2: a reload lands on the first module's configured target; reopen the 表 list.
  await openTables(page)
  await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
  await expectCurrentView(page, '分配权限')
  await page.getByRole('button', { name: '配置', exact: true }).click()
  await page
    .locator('.arco-modal:visible')
    .last()
    .getByRole('link', { name: 'DEFAULT#2', exact: true })
    .click()
  const referencePage = page.waitForResponse((response) => {
    const url = new URL(response.url())
    return (
      url.pathname === '/api/data/sys_table' &&
      url.searchParams.get('source_field') === 'realtable_id' &&
      response.ok()
    )
  })
  await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
  const { total: metadataCount } = (await (await referencePage).json()) as { total: number }
  expect(metadataCount).toBeGreaterThan(20)
  await expect(
    page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('heading', { name: /多选结果/ }),
  ).toBeVisible()
  const picker = page.locator('.arco-modal:visible').last()
  await picker.getByRole('button', { name: '添加全部', exact: true }).click()
  await expect(picker.locator('.reference-results h3')).toHaveText(`多选结果 ${metadataCount}`)
  await capture(page, 'reference-filter', 1440)
  await picker.locator('.reference-results .arco-checkbox').first().click()
  await picker.getByRole('button', { name: '移除选中行', exact: true }).click()
  await expect(picker.locator('.reference-results h3')).toHaveText(`多选结果 ${metadataCount - 1}`)
  await picker.getByRole('button', { name: '移除全部', exact: true }).click()
  await picker.locator('tbody .arco-checkbox').first().click()
  await picker.getByRole('button', { name: '确定', exact: true }).click()
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await expect(page.getByTestId('current-filter')).toContainText('满足 包含(')
  // A chosen set shows read-only; the icon now clears it (object_query toggle_m).
  await page.getByRole('button', { name: '清除实际数据库表条件', exact: true }).click()
  await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
  await page
    .locator('.arco-modal:visible')
    .last()
    .locator('.arco-checkbox')
    .filter({ hasText: '排除' })
    .click()
  await page.locator('.arco-modal:visible').last().locator('tbody .arco-checkbox').nth(1).click()
  await page
    .locator('.arco-modal:visible')
    .last()
    .getByRole('button', { name: '确定', exact: true })
    .click()
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await expect(page.getByTestId('current-filter')).toContainText('不包含(')
  await page.getByRole('button', { name: '清除实际数据库表条件', exact: true }).click()
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await page.locator('.ag-header-select-all').click()
  // Select-all takes the current page, which holds 20 rows by default (2026-11-10).
  await expect(page.getByText('已选 20 条', { exact: true })).toBeVisible()
  await page.locator('.ag-header-select-all').click()
  // Wait for the sorted page before editing: rows rendered by a late response would replace
  // the cell being edited (more likely with 20 rows per page).
  const sorted = page.waitForResponse(
    (response) =>
      response.url().includes('/api/data/') && new URL(response.url()).searchParams.has('sort'),
  )
  await page.getByRole('columnheader', { name: '序号', exact: false }).click()
  await sorted
  await expect(page.locator('.list-grid .ag-row').first()).toBeVisible()
  await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
  const cell = page.locator('.ag-cell[col-id="orderno"]').first()
  const oldOrder = Number(await cell.locator('input').inputValue())
  await cell.locator('input').fill(String(oldOrder + 1))
  await cell.locator('input').press('Enter')
  await capture(page, 'edit-mode', 1440)
  await page.getByRole('button', { name: /保存修改/ }).click()
  await expect(page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效')).toBeVisible()
  await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
  await menu(page, '字段')
  await expect(page.locator('.selection-note')).toContainText('共')
  await page.getByRole('button', { name: '下页', exact: true }).click()
  await expect(page.getByTestId('page-range')).toContainText('第 21–40 条，共 ')
  await page.getByRole('combobox', { name: '每页行数' }).selectOption('30')
  await expect(page.getByTestId('page-range')).toContainText('第 21–50 条，共 ')
  expect(errors).toEqual([])
})
test('通用对象：新增 / 分组必填 / 固定父键与引用跳转 / 子表新增行和行内编辑 / 修改删除', async ({
  page,
}) => {
  await login(page)
  await menu(page, '字段选项组')
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  await expect(page.getByRole('heading', { name: '新增字段选项组' })).toBeVisible()
  await expect(page.locator('.required-label').first()).toHaveCSS('color', /.*/)
  const name = 'R0浏览器演示-' + Date.now()
  await input(page, '名称').fill(name)
  // Hold the post-save record read so the reload/tab race is deterministic.
  let releaseRead!: () => void
  let reading = false
  let savedID = 0
  const readGate = new Promise<void>((resolve) => (releaseRead = resolve))
  const saved = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === '/api/data/sys_limitvalue_group' &&
      response.request().method() === 'POST',
  )
  const readCancelled = page.waitForEvent('requestfailed', {
    predicate: (request) =>
      /^\/api\/data\/sys_limitvalue_group\/\d+$/.test(new URL(request.url()).pathname) &&
      request.method() === 'GET',
  })
  await page.route(
    /\/api\/data\/sys_limitvalue_group\/\d+(?:\?|$)/,
    async (route) => {
      reading = true
      savedID = Number(new URL(route.request().url()).pathname.split('/').at(-1))
      await readGate
      await route.continue()
    },
    { times: 1 },
  )
  try {
    await page.getByRole('button', { name: '保存', exact: true }).click()
    expect((await saved).status()).toBe(201)
    await expect(page.getByRole('heading', { name: '编辑字段选项组' })).toBeVisible()
    await expect.poll(() => reading).toBe(true)
    const tabs = page.locator('.object-sections [role="tab"]')
    await expect(tabs).toHaveCount(4)
    for (const tab of await tabs.all()) await expect(tab).toBeDisabled()
    // CX3-4: a completed write can close while its cancellable reload is pending.
    await page.locator('.object-modal > .arco-modal-header .arco-modal-close-btn').click()
    await expect(page.locator('.object-modal')).toHaveCount(0)
    await expect(page.locator('.arco-modal-simple')).toHaveCount(0)
  } finally {
    releaseRead()
  }
  expect((await readCancelled).failure()?.errorText).toBe('net::ERR_ABORTED')
  await expect(page.locator('.object-modal')).toHaveCount(0)
  const persisted = await page.request.get(`/api/data/sys_limitvalue_group/${savedID}`)
  expect(persisted.status()).toBe(200)
  expect((await persisted.json()).name).toBe(name)
  await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
  await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
    /arco-btn-loading/,
  )
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await expect(page.locator('.selection-note')).toHaveText('共 1 条')
  await page.getByRole('button', { name: `打开记录 ${savedID}`, exact: true }).click()
  await expect(page.getByRole('tab', { name: '操作日志', exact: true })).toBeVisible()
  await page.locator('.object-modal .arco-tabs-tab').filter({ hasText: '字段选项值' }).click()
  await page.getByRole('button', { name: '新增行', exact: true }).click()
  await page.locator('.new-row-form label').filter({ hasText: '值 *' }).locator('input').fill('R0')
  await page
    .locator('.new-row-form label')
    .filter({ hasText: '显示 *' })
    .locator('input')
    .fill('演示行')
  // Unstaged child-row input is also an unsaved object descendant.
  await page
    .locator('.object-modal .object-toolbar')
    .getByRole('button', { name: '关闭', exact: true })
    .click()
  await expect(page.locator('.arco-modal-simple')).toContainText('放弃未保存的修改？')
  await page.getByRole('button', { name: '继续编辑', exact: true }).click()
  await expect(
    page.locator('.new-row-form label').filter({ hasText: '显示 *' }).locator('input'),
  ).toHaveValue('演示行')
  await page.getByRole('button', { name: '保存行', exact: true }).click()
  await expect(page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效')).toBeVisible()
  await expect(
    page.locator('.child-card .ag-cell[col-id="description"] input').first(),
  ).toHaveValue('演示行')
  await page
    .locator('.child-card .ag-cell[col-id="description"] input')
    .first()
    .fill('演示行已修改')
  await page.locator('.child-card .ag-cell[col-id="description"] input').first().press('Enter')
  await page
    .locator('.child-card')
    .getByRole('button', { name: /保存修改/ })
    .click()
  await expect(page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效')).toBeVisible()
  // This next section tests the single-object return stack; select its explicit NP mode.
  // Earlier steps above exercised the default Y panel and editable grid.
  const masterMeta = await (await page.request.get('/api/meta/sys_limitvalue_group')).json()
  const childMeta = await (await page.request.get('/api/meta/sys_limitvalue')).json()
  const relations = await (
    await page.request.get(
      `/api/data/sys_refbytable?parent_table=sys_table&parent_id=${masterMeta.id}`,
    )
  ).json()
  const relation = relations.rows.find(
    (r: { sys_refby_table_id: number }) => r.sys_refby_table_id === childMeta.id,
  )
  const csrf = (await (await page.request.get('/api/me')).json()).csrf
  const setMode = async (mode: string) => {
    const response = await page.request.patch(`/api/data/sys_refbytable/${relation.id}`, {
      headers: { 'X-XHSKY-CSRF': csrf },
      data: { inlinemode: mode },
    })
    expect(response.status()).toBe(200)
    await publishMetadata(page)
  }
  await setMode('NP')
  try {
    await page.locator('.object-toolbar').getByRole('button', { name: '刷新', exact: true }).click()
    await page.locator('.object-modal .arco-tabs-tab').filter({ hasText: '字段选项值' }).click()
    await page
      .locator('.child-card')
      .getByRole('button', { name: /打开记录/ })
      .first()
      .click()
    await expect(page.getByRole('heading', { name: '编辑字段选项值' })).toBeVisible()
  } finally {
    await setMode(relation.inlinemode)
  }
  // A child object's parent is fixed. It remains a readable/jumpable reference,
  // while ordinary single-reference selection is covered by q-legacy-query/T05.
  const fixedParent = page.locator('.object-modal [data-field-key="sys_limitvalue_group_id"]')
  await expect(fixedParent.locator('.field-readonly')).toContainText(name)
  await expect(page.getByRole('button', { name: '组别选择引用', exact: true })).toHaveCount(0)
  await input(page, '显示').fill('演示行单对象修改')
  await page.locator('.object-modal').getByRole('button', { name: '保存', exact: true }).click()
  await expect(page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效')).toBeVisible()
  await expect(page.locator('.object-modal .arco-spin-loading')).toHaveCount(0)
  await fixedParent.getByRole('link').click()
  await expect(page.getByRole('heading', { name: '编辑字段选项组' })).toBeVisible()
  await page.getByRole('button', { name: '← 返回', exact: true }).click()
  await expect(page.getByRole('heading', { name: '编辑字段选项值' })).toBeVisible()
  await page.getByRole('button', { name: '删除对象', exact: true }).click()
  await page
    .locator('.arco-modal:visible')
    .last()
    .getByRole('button', { name: '确认删除', exact: true })
    .click()
  await expect(page.getByRole('heading', { name: '编辑字段选项组' })).toBeVisible()
  await input(page, '名称').fill(name + '-修改')
  await page.getByRole('button', { name: '保存', exact: true }).click()
  await page.getByRole('button', { name: '删除对象', exact: true }).click()
  await page
    .locator('.arco-modal:visible')
    .last()
    .getByRole('button', { name: '确认删除', exact: true })
    .click()
  await expect(page.getByRole('heading', { name: '字段选项组', exact: true })).toBeVisible()
})
test('模板补充：个人视图配置与默认排序 / 范围条件 / 折叠 / 引用弹窗分页 / 编辑取消', async ({
  page,
}) => {
  await login(page)
  await menu(page, '子系统')
  await page.getByRole('textbox', { name: '名称', exact: true }).fill('系统')
  // Original number input: one box, "1~100" is BETWEEN (QueryUtils.toSQLClause).
  await page.getByRole('textbox', { name: '序号', exact: true }).fill('1~100')
  await page.getByRole('textbox', { name: '序号', exact: true }).press('Enter')
  await expect(page.getByTestId('current-filter')).toContainText('(序号:1~100)')
  await expect(page.getByTestId('current-filter')).toContainText('(名称 包含 系统)')
  await page.getByRole('textbox', { name: '序号', exact: true }).fill('')
  await page.getByRole('textbox', { name: '名称', exact: true }).fill('')
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await page.getByRole('button', { name: /▾ 查询条件 - 子系统/ }).click()
  await expect(page.locator('.query-fields')).toBeHidden()
  await page.getByRole('button', { name: /◂ 查询条件 - 子系统/ }).click()
  // qlc 新增 → querydef: tree node 序号 into 排序字段, reverse it, 另存为, then switch to it.
  await page.getByRole('button', { name: '配置', exact: true }).click()
  const config = page.locator('.arco-modal:visible').last()
  await config.getByRole('button', { name: '新增', exact: true }).click()
  const editor = page.locator('.querydef-modal')
  await editor.getByRole('listbox', { name: '排序字段' }).focus()
  await editor
    .getByRole('tree', { name: '可用字段' })
    .getByRole('link', { name: '序号', exact: true })
    .click()
  await expect(editor.getByRole('listbox', { name: '排序字段' })).toContainText('序号(升序)')
  await editor.getByRole('listbox', { name: '排序字段' }).selectOption({ label: '序号(升序)' })
  await editor.getByRole('button', { name: '反向排序', exact: true }).click()
  await expect(editor.getByRole('listbox', { name: '排序字段' })).toContainText('序号(降序)')
  await editor.getByRole('button', { name: '保存', exact: true }).click()
  const saveAs = page.locator('.arco-modal:visible').last()
  await saveAs.getByRole('textbox', { name: '新的模板名称', exact: true }).fill('R0个人视图')
  await saveAs.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.getByText('操作完成')).toBeVisible()
  await editor.getByRole('button', { name: '关闭', exact: true }).click()
  await config.getByRole('link', { name: 'R0个人视图', exact: true }).click()
  await expectCurrentView(page, 'R0个人视图')
  await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
  const cell = page.locator('.ag-cell[col-id="orderno"]').first()
  await cell.locator('input').fill('999')
  await cell.locator('input').press('Enter')
  await expect(page.getByRole('button', { name: '取消修改', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '取消修改', exact: true }).click()
  await expect(page.locator('.ag-cell[col-id="orderno"] input').first()).not.toHaveValue('999')
  await menu(page, '字段')
  await page.getByRole('button', { name: '外键(FK)多选过滤', exact: true }).click()
  const picker = page.locator('.arco-modal:visible').last()
  await picker.locator('.arco-pagination-item-next').click()
  await expect(picker.locator('.arco-pagination-item-active')).toHaveText('2')
  await picker.getByRole('button', { name: '取消', exact: true }).click()
})
for (const width of [1440, 390])
  test(`视觉与导航 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await expect(page.getByRole('heading', { name: '登录工作空间' })).toBeVisible()
    await capture(page, 'login', width)
    await login(page)
    await expect(page.getByRole('button', { name: '打开记录 10010', exact: true })).toBeVisible()
    await expect(page.locator('.toolbar-query-actions button')).toHaveText([
      '查找',
      '配置',
      '☆ 收藏夹',
    ])
    await expect(page.locator('.toolbar-record-actions button')).toHaveText([
      '＋ 新增',
      '保存',
      '删除',
      '刷新',
      '更多',
    ])
    await expect(page.getByRole('button', { name: '保存修改', exact: true })).toBeDisabled()
    await capture(page, 'list', width)
    if (width === 1440) {
      const geometry = await page.evaluate(() => ({
        sidebarBottom: document.querySelector('.sidebar')!.getBoundingClientRect().bottom + scrollY,
        shellBottom: document.querySelector('.app-shell')!.getBoundingClientRect().bottom + scrollY,
        // The decorative footer was removed; the workspace still fills the shell.
        workspaceBottom:
          document.querySelector('.workspace')!.getBoundingClientRect().bottom + scrollY,
        viewport: innerHeight,
      }))
      expect(geometry.shellBottom).toBeGreaterThanOrEqual(geometry.viewport)
      expect(Math.abs(geometry.sidebarBottom - geometry.shellBottom)).toBeLessThanOrEqual(1)
      expect(Math.abs(geometry.workspaceBottom - geometry.shellBottom)).toBeLessThanOrEqual(1)
    }
    await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
    await expect(page.locator('.ag-cell[col-id="orderno"] input').first()).toBeVisible()
    await capture(page, 'edit-mode', width)
    await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
    if (width === 390) await page.getByRole('button', { name: '展开菜单', exact: true }).click()
    await capture(page, 'shell', width)
    if (width === 390) await page.getByRole('button', { name: '关闭菜单' }).click()
    await page.getByRole('button', { name: '配置', exact: true }).click()
    await capture(page, 'view-config', width)
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    const me = await (await page.request.get('/api/me')).json()
    const headers = { 'X-XHSKY-CSRF': me.csrf }
    const groupName = `R0-visual-${width}-${Date.now()}`
    const created = await page.request.post('/api/data/sys_limitvalue_group', {
      headers,
      data: { name: groupName },
    })
    expect(created.status()).toBe(201)
    const groupID = (await created.json()).id as number
    const childIDs: number[] = []
    try {
      for (const [value, description] of [
        ['Y', '是'],
        ['N', '否'],
      ]) {
        const child = await page.request.post('/api/data/sys_limitvalue', {
          headers,
          data: { sys_limitvalue_group_id: groupID, value, description },
        })
        expect(child.status()).toBe(201)
        childIDs.push((await child.json()).id)
      }
      await menu(page, '字段选项组')
      await page.getByRole('textbox', { name: '名称', exact: true }).fill(groupName)
      await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
        /arco-btn-loading/,
      )
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await expect(page.getByTestId('current-filter')).toContainText(groupName)
      await expect(page.locator('.selection-note')).toHaveText('共 1 条')
      await page.getByRole('button', { name: `打开记录 ${groupID}`, exact: true }).click()
      await expect(page.getByRole('heading', { name: '编辑字段选项组' })).toBeVisible()
      const printChoices = await (
        await page.request.get('/api/bc/print/sys_limitvalue_group/templates')
      ).json()
      expect(printChoices.templates.some((t: { type: string }) => t.type === 'O')).toBe(false)
      await expect(page.locator('.object-toolbar button')).toHaveText([
        '保存',
        '删除',
        '复制',
        '刷新',
        '更多',
        '关闭',
        '← 上一条',
        '下一条 →',
      ])
      await expect(page.locator('.object-actions')).toHaveCount(0)
      await expect(
        page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }),
      ).toBeVisible()
      await page.locator('.object-modal .arco-modal-body').evaluate((el) => {
        el.scrollTop = 0
      })
      await capture(page, 'object-form', width)
      await page
        .locator('.object-sections')
        .getByRole('tab')
        .filter({ hasText: '字段选项值' })
        .click()
      await page.locator('.object-modal .arco-modal-body').evaluate((el) => {
        const tab = el.querySelector('.child-card')
        const toolbar = el.querySelector('.object-toolbar') as HTMLElement | null
        if (tab) el.scrollTop = (tab as HTMLElement).offsetTop - (toolbar?.offsetHeight ?? 0) - 24
      })
      await capture(page, 'object', width)
      await page
        .locator('.object-modal')
        .getByRole('button', { name: 'Close', exact: true })
        .click()
    } finally {
      for (const id of childIDs) {
        const removed = await page.request.delete(`/api/data/sys_limitvalue/${id}`, { headers })
        expect(removed.status()).toBe(200)
      }
      const removed = await page.request.delete(`/api/data/sys_limitvalue_group/${groupID}`, {
        headers,
      })
      expect(removed.status()).toBe(200)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    // 报表中心 was cancelled (2026-11-14); 报表分析 holds the report menus.
    await expect(page.getByRole('button', { name: '报表中心', exact: true })).toHaveCount(0)
    await page.getByRole('button', { name: '报表分析', exact: true }).click()
    const workspaceBottom = await page
      .locator('.workspace')
      .evaluate((el) => el.getBoundingClientRect().bottom)
    expect(Math.abs(workspaceBottom - 1000)).toBeLessThanOrEqual(1)
    await capture(page, 'report', width)
  })
