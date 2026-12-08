import { publishConfigurationChange } from './meta-publish'
import { revealMenu } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-t'
// The list has no separate 列表布局 selector: the current view is the ✓ entry in 配置 → 切换视图.
async function expectCurrentView(page: Page, name: string) {
  await page.getByRole('button', { name: '配置', exact: true }).click()
  const views = page.locator('.view-switch-modal:visible')
  await expect(views.locator('a[aria-current="true"]')).toHaveText(name)
  await views.locator('.arco-modal-close-btn').click()
  await expect(views).toHaveCount(0)
}

async function login(page: Page, width: number) {
  await page.setViewportSize({ width, height: 1000 })
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
async function menu(page: Page, label: string) {
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, label)
  await page
    .locator('aside')
    .getByRole('menuitem')
    .filter({ hasText: new RegExp('^▤?' + label + '$') })
    .click()
  await expect(page.getByRole('heading', { name: label, exact: false })).toBeVisible()
}
async function request(page: Page, path: string, body?: Record<string, unknown>, method?: string) {
  const csrf = await page.evaluate(async () => (await (await fetch('/api/me')).json()).csrf)
  const response = await page.request.fetch('/api' + path, {
    method: method ?? (body ? 'POST' : 'GET'),
    headers: { 'X-XHSKY-CSRF': csrf, 'Idempotency-Key': crypto.randomUUID() },
    data: body,
  })
  expect(response.status(), await response.text()).toBeLessThan(300)
  if (response.ok()) await publishConfigurationChange(page, path, method ?? (body ? 'POST' : 'GET'))
  return response.json()
}
async function shot(page: Page, name: string, width: number) {
  await expect(page.locator('.arco-message')).toHaveCount(0)
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBeLessThanOrEqual(0)
  await page.screenshot({
    path: `${verify}/T-R2-${name}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`T01/T03 模块、折叠、视图三列表新增修改 ${width}`, async ({ page }) => {
    await login(page, width)
    await menu(page, '表')
    // qlc.jsp 新增 → querydef.jsp: tree (reference expands), > < ↑ ↓, double-click edit, 另存为.
    await page.getByRole('button', { name: '配置', exact: true }).click()
    const config = page.locator('.view-switch-modal')
    await expect(config).not.toHaveClass(/zoom-modal-enter-active/)
    await config.getByRole('button', { name: '新增', exact: true }).click()
    let editor = page.locator('.querydef-modal')
    const name = `T-R2-view-${width}-${Date.now()}`
    const display = editor.getByRole('listbox', { name: '列表显示字段' })
    const filters = editor.getByRole('listbox', { name: '条件过滤字段' })
    const tree = editor.getByRole('tree', { name: '可用字段' })
    await expect(tree.getByRole('link', { name: '名称', exact: true })).toBeVisible()
    // Expand 安全目录 and add 安全目录.类别 to the conditions (reference chain).
    await filters.focus()
    await tree.getByRole('button', { name: '展开 安全目录', exact: true }).click()
    await tree.getByRole('link', { name: '安全目录.类别', exact: true }).click()
    await expect(filters).toContainText('安全目录.类别')
    await expect(editor.getByRole('status')).toContainText('已添加到列表(条件过滤字段)')
    // Same node again: duplicate message, nothing added.
    await tree.getByRole('link', { name: '安全目录.类别', exact: true }).click()
    await expect(editor.getByRole('status')).toContainText(
      '字段已经在当前选中的列表(条件过滤字段)当中了',
    )
    // First display field: move it down, then double-click to edit its description.
    const first = (await display.locator('option').first().textContent())!.trim()
    await display.selectOption({ index: 0 })
    await editor.getByRole('button', { name: '列表显示字段下移', exact: true }).click()
    await expect(display.locator('option').nth(1)).toHaveText(first)
    // Option coordinates inside a <select> are unreliable; select, then double-click the list.
    await display.selectOption({ index: 1 })
    await display.dispatchEvent('dblclick')
    const field = page.locator('.arco-modal:visible').last()
    await field.getByRole('textbox', { name: '描述', exact: true }).fill('T自定义描述')
    await field.getByRole('button', { name: '确定', exact: true }).click()
    await expect(display.locator('option').nth(1)).toHaveText('T自定义描述')
    await shot(page, 'view', width)
    await editor.getByRole('button', { name: '保存', exact: true }).click()
    let saveAs = page.locator('.arco-modal:visible').last()
    await saveAs.getByRole('textbox', { name: '新的模板名称', exact: true }).fill(name)
    await saveAs.getByRole('button', { name: '确定', exact: true }).click()
    await expect(editor.getByRole('combobox', { name: '切换模板' })).toHaveValue(/^-\d+$/)
    await editor.getByRole('button', { name: '关闭', exact: true }).click()
    // 修改 from the view list: rename through 另存为 is not needed, 保存 updates in place.
    await config.getByRole('link', { name: '修改 ' + name, exact: true }).click()
    editor = page.locator('.querydef-modal')
    await expect(
      editor.getByRole('listbox', { name: '列表显示字段' }).locator('option').nth(1),
    ).toHaveText('T自定义描述')
    await expect(editor.getByRole('listbox', { name: '条件过滤字段' })).toContainText(
      '安全目录.类别',
    )
    await editor.getByRole('listbox', { name: '条件过滤字段' }).focus()
    await editor
      .getByRole('tree', { name: '可用字段' })
      .getByRole('link', { name: '快捷码', exact: true })
      .click()
    await editor.getByRole('button', { name: '保存', exact: true }).click()
    await expect(page.getByText('操作完成').last()).toBeVisible()
    await editor.getByRole('button', { name: '关闭', exact: true }).click()
    // Clicking the name switches the list to it (qlc.switchView).
    await config.getByRole('link', { name, exact: true }).click()
    await expectCurrentView(page, name)
    await expect(page.locator('.query-card')).toContainText('安全目录.类别')
    saveAs = page.locator('.arco-modal:visible')
    await expect(saveAs).toHaveCount(0)
    const model = await request(page, '/meta/sys_table')
    const view = model.layouts.find((v: { name: string }) => v.name === name)
    expect(view.selections[1].d).toBe('T自定义描述')
    expect(view.conditions.map((c: { d: string }) => c.d)).toContain('快捷码')
    await request(page, '/views/sys_table', {
      mode: 'delete',
      view,
      expected: view.revision,
    })
    await page.reload()
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    if (width === 390) await page.getByRole('button', { name: '展开菜单', exact: true }).click()
    const submenu = page
      .locator('aside .arco-menu-inline-header')
      .filter({ hasText: '元数据层' })
      .first()
    await submenu.click()
    await submenu.click()
    await expect(
      page
        .locator('aside')
        .getByRole('menuitem')
        .filter({ hasText: /^▤?表$/ }),
    ).toBeVisible()
  })
  test(`T04/T18 收藏维护两个入口及原选项 ${width}`, async ({ page }) => {
    await login(page, width)
    const originalOptions = await request(page, '/c/me/options')
    const originalFavorite = (await request(page, '/favorites/manage?kind=menu')).find(
      (f: { table: string }) => f.table === 'sys_table',
    )
    await menu(page, '表')
    await page.getByRole('button', { name: '☆ 收藏夹', exact: true }).click()
    await page
      .locator('.arco-modal:visible')
      .last()
      .getByRole('button', { name: '取消', exact: true })
      .click()
    await page.getByRole('button', { name: '☆ 收藏夹', exact: true }).click()
    await page.getByRole('button', { name: '确认添加', exact: true }).click()
    await menu(page, '我的收藏夹')
    const row = page.locator('tbody tr').filter({ hasText: 'table:sys_table' }).first()
    await row.getByRole('button', { name: '修改', exact: true }).click()
    let dialog = page.locator('.arco-modal:visible').last()
    await expect(dialog.getByLabel('菜单名称', { exact: true })).toBeEnabled()
    await dialog.getByLabel('菜单名称', { exact: true }).fill('T我的表')
    await dialog.getByRole('button', { name: '保存', exact: true }).click()
    await expect(dialog.getByRole('button', { name: '保存', exact: true })).toBeEnabled()
    await expect(dialog.locator('.dirty-state')).toHaveCount(0)
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.locator('aside')).toContainText('T我的表')
    await request(page, '/favorites/sys_subsystem', undefined, 'DELETE')
    await page.getByRole('button', { name: '新增', exact: true }).click()
    dialog = page.locator('.arco-modal:visible').last()
    await dialog.getByLabel('收藏来源表单', { exact: true }).click()
    await page
      .locator('.arco-select-option:visible')
      .filter({ hasText: /^子系统$/ })
      .click()
    await expect(dialog.getByLabel('菜单名称', { exact: true })).toHaveValue('子系统')
    await dialog.getByRole('button', { name: '保存', exact: true }).click()
    await expect(dialog.getByRole('button', { name: '保存', exact: true })).toBeEnabled()
    await expect(dialog.locator('.dirty-state')).toHaveCount(0)
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.locator('tbody')).toContainText('table:sys_subsystem')
    await menu(page, '收藏夹')
    await page.getByRole('button', { name: '新增', exact: true }).click()
    dialog = page.locator('.arco-modal:visible').last()
    await dialog.getByLabel('菜单名称', { exact: true }).fill('T文件收藏' + width)
    await dialog.getByLabel('菜单链接', { exact: true }).fill('file:///e/test.txt')
    await dialog.getByLabel('目标窗口', { exact: true }).click()
    await expect(page.locator('.arco-select-option:visible')).toHaveText([
      '新窗口',
      '自身窗口',
      '父窗口',
      '顶层窗口',
      '弹出窗口',
    ])
    await page
      .locator('.arco-select-option:visible')
      .filter({ hasText: /^新窗口$/ })
      .click()
    await dialog
      .locator('.arco-checkbox')
      .filter({ hasText: /^公用$/ })
      .click()
    await dialog.getByRole('button', { name: '保存', exact: true }).click()
    await expect(dialog.getByRole('button', { name: '保存', exact: true })).toBeEnabled()
    await expect(dialog.locator('.dirty-state')).toHaveCount(0)
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.locator('tbody')).toContainText('T文件收藏' + width)
    await shot(page, 'favorites', width)
    await page.getByRole('button', { name: '设置', exact: true }).click()
    dialog = page.locator('.c-options-modal')
    const cashier = dialog.getByRole('switch', { name: '是否需要出纳签字', exact: true })
    await expect(cashier).toBeVisible()
    if ((await cashier.getAttribute('aria-checked')) === 'true') await cashier.click()
    await dialog.getByLabel('警告声', { exact: true }).click()
    await page
      .locator('.arco-select-option:visible')
      .filter({ hasText: /^声音7$/ })
      .click()
    await shot(page, 'options', width)
    await dialog.getByRole('button', { name: '确定', exact: true }).click()
    expect((await request(page, '/c/me/options')).values.portal185).toBe('否')
    await page.getByRole('button', { name: '设置', exact: true }).click()
    if ((await cashier.getAttribute('aria-checked')) !== 'true') await cashier.click()
    await dialog.getByRole('button', { name: '取消', exact: true }).click()
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    expect((await request(page, '/c/me/options')).values.portal185).toBe('否')
    const options = await request(page, '/c/me/options')
    await request(
      page,
      '/c/me/options',
      { values: originalOptions.values, version: options.version },
      'PATCH',
    )
    await request(page, '/favorites/sys_subsystem', undefined, 'DELETE')
    const bookmarks = await request(page, '/favorites/manage?kind=link')
    for (const entry of bookmarks.filter((e: { name: string }) => e.name === 'T文件收藏' + width))
      await request(page, '/favorites/manage?kind=link', {
        id: entry.id,
        version: entry.version,
        delete: true,
      })
    if (originalFavorite) {
      const current = (await request(page, '/favorites/manage?kind=menu')).find(
        (f: { table: string }) => f.table === 'sys_table',
      )
      await request(page, '/favorites/manage?kind=menu', {
        table: 'sys_table',
        name: originalFavorite.name,
        order: originalFavorite.order,
        active: originalFavorite.active,
        version: current.version,
      })
    } else await request(page, '/favorites/sys_table', undefined, 'DELETE')
  })
  test(`T05/T09/T12 引用混合过滤、单选与跳转 ${width}`, async ({ page }) => {
    await login(page, width)
    await menu(page, '表')
    await page.getByRole('button', { name: '实际数据库表多选过滤', exact: true }).click()
    let picker = page.locator('.arco-modal:visible').last()
    await picker.locator('tbody .arco-checkbox').first().click()
    await picker
      .locator('.arco-checkbox')
      .filter({ hasText: /^排除$/ })
      .click()
    await picker.locator('tbody .arco-checkbox').nth(1).click()
    await expect(
      picker
        .locator('.reference-results')
        .getByRole('button', { name: /^反转条件/ })
        .filter({ hasText: /^包含$/ }),
    ).toHaveCount(1)
    await expect(
      picker
        .locator('.reference-results .reference-excluded')
        .getByRole('button', { name: /^反转条件/ }),
    ).toHaveText('排除')
    await expect(picker.getByRole('button', { name: '确定', exact: true })).toBeInViewport()
    expect(
      await picker
        .locator('thead th')
        .nth(1)
        .evaluate((el) => el.getBoundingClientRect().width),
    ).toBeGreaterThanOrEqual(120)
    await shot(page, 'reference', width)
    await picker.getByRole('button', { name: '确定', exact: true }).click()
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await expect(page.getByTestId('current-filter')).toContainText('不包含(')
    await expect(page.getByTestId('current-filter')).toContainText('包含(')
    await page.getByRole('button', { name: '清除实际数据库表条件', exact: true }).click()
    await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
      /arco-btn-loading/,
    )
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await expect(page.getByTestId('current-filter')).not.toContainText('实际数据库表')
    const editGroup = await request(page, '/data/sys_limitvalue_group', {
      name: 'T-R2-edit-' + width + '-' + Date.now(),
    })
    const editDescription = 'T-R2-edit-' + width + '-' + editGroup.id
    const editRow = await request(page, '/data/sys_limitvalue', {
      sys_limitvalue_group_id: editGroup.id,
      orderno: 7,
      value: 'T',
      description: editDescription,
    })
    await menu(page, '字段选项值')
    await page
      .locator('.query-field')
      .filter({ hasText: /^显示$/ })
      .locator('input')
      .fill(editDescription)
    await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
      /arco-btn-loading/,
    )
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await expect(page.locator('.selection-note')).toHaveText('共 1 条')
    await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
    const cell = page.locator('.ag-cell[col-id="orderno"] input').first()
    const old = await cell.inputValue()
    await cell.fill(String(Number(old) + 1))
    await cell.press('Enter')
    const reloaded = page.waitForResponse(
      (r) => r.url().includes('/api/data/sys_limitvalue?') && r.request().method() === 'GET',
    )
    await page.getByRole('button', { name: /保存修改/ }).click()
    await reloaded
    await expect(page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效')).toBeVisible()
    await expect(page.getByRole('button', { name: /保存修改/ })).not.toHaveClass(/arco-btn-loading/)
    await expect(cell).toHaveValue(String(Number(old) + 1))
    await expect(page.locator('.ag-overlay-loading-center')).toHaveCount(0)
    await cell.fill(old)
    await cell.press('Enter')
    const restored = page.waitForResponse(
      (r) => r.url().includes('/api/data/sys_limitvalue?') && r.request().method() === 'GET',
    )
    await page.getByRole('button', { name: /保存修改/ }).click()
    await restored
    await expect(page.getByRole('button', { name: /保存修改/ })).not.toHaveClass(/arco-btn-loading/)
    await expect(cell).toHaveValue(old)
    await page.getByRole('switch', { name: '编辑模式', exact: true }).click()
    await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
    await page
      .locator('.object-form')
      .getByRole('button', { name: '组别选择引用', exact: true })
      .click()
    picker = page.locator('.arco-modal:visible').last()
    await expect(
      picker.locator('.reference-footer').getByRole('button', { name: '新增', exact: true }),
    ).toBeVisible()
    await picker
      .locator('.reference-footer')
      .getByRole('button', { name: '新增', exact: true })
      .click()
    const createDialog = page.locator('.arco-modal:visible').last()
    const groupName = 'T-R2-picker-' + width + '-' + Date.now()
    await createDialog.getByRole('textbox', { name: '名称', exact: true }).fill(groupName)
    await createDialog.getByRole('button', { name: '保存并返回', exact: true }).click()
    await expect(createDialog).not.toContainText('保存并返回')
    // A single lookup returns the new record directly.
    await expect(page.locator('.reference-modal:visible')).toHaveCount(0)
    const group = (
      await request(
        page,
        '/data/sys_limitvalue_group?filter=' +
          encodeURIComponent(JSON.stringify({ name: groupName })),
      )
    ).rows[0]
    expect(group.name).toBe(groupName)

    await expect(
      page.locator('.object-form').getByRole('button', { name: '跳转组别', exact: true }),
    ).toBeVisible()
    await page
      .locator('.object-form')
      .getByRole('button', { name: '跳转组别', exact: true })
      .click()
    await page.getByRole('button', { name: '继续编辑', exact: true }).click()
    await expect(page.getByRole('heading', { name: '新增字段选项值', exact: true })).toBeVisible()
    await page
      .locator('.object-form')
      .getByRole('button', { name: '跳转组别', exact: true })
      .click()
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    await expect(page.getByRole('heading', { name: '编辑字段选项组', exact: true })).toBeVisible()
    await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.getByRole('heading', { name: '新增字段选项值', exact: true })).toBeVisible()
    await request(page, '/data/sys_limitvalue_group/' + group.id, undefined, 'DELETE')
    await page
      .locator('.object-form')
      .getByRole('button', { name: '组别选择引用', exact: true })
      .click()
    await page.locator('.arco-modal:visible').last().locator('tbody tr').first().dblclick()
    await expect(page.locator('.arco-modal:visible')).toHaveCount(1)
    await expect(
      page.locator('.object-form').getByRole('button', { name: '跳转组别', exact: true }),
    ).toBeVisible()
    await request(page, '/data/sys_limitvalue/' + editRow.id, undefined, 'DELETE')
    await request(page, '/data/sys_limitvalue_group/' + editGroup.id, undefined, 'DELETE')
  })
  test(`T13/T14 子表固定父键、暂存及立即保存 ${width}`, async ({ page }) => {
    await login(page, width)
    const groupName = 'T-R2-child-' + width + '-' + Date.now()
    const group = await request(page, '/data/sys_limitvalue_group', {
      name: groupName,
    })
    await menu(page, '字段选项组')
    await page
      .locator('.query-field')
      .filter({ hasText: /^名称$/ })
      .locator('input')
      .fill(groupName)
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page
      .locator('.data-page-base')
      .getByRole('button', { name: '打开记录 ' + group.id, exact: true })
      .click()
    await page.locator('.object-modal .arco-tabs-tab').filter({ hasText: '字段选项值' }).click()
    await page.getByRole('button', { name: '新增行', exact: true }).click()
    await page.getByRole('button', { name: '保存行', exact: true }).click()
    await expect(page.locator('.new-row-card')).toContainText('不能为空')
    const form = page.locator('.new-row-form')
    await form
      .locator('label')
      .filter({ hasText: /^值 \*/ })
      .locator('input')
      .fill('T1')
    await form
      .locator('label')
      .filter({ hasText: /^显示 \*/ })
      .locator('input')
      .fill('T暂存行')
    await form
      .locator('.arco-checkbox')
      .filter({ hasText: /^输入后立刻保存$/ })
      .click()
    await page.getByRole('button', { name: '保存行', exact: true }).click()
    const query =
      '/data/sys_limitvalue?filter=' +
      encodeURIComponent(JSON.stringify({ sys_limitvalue_group_id: group.id }))
    expect((await request(page, query)).total).toBe(0)
    if (width === 390)
      await page.locator('.child-card .ag-body-horizontal-scroll-viewport').evaluate((el) => {
        el.scrollLeft = 600
      })
    await expect(page.locator('.child-card .ag-cell[col-id="description"] input')).toHaveValue(
      'T暂存行',
    )
    await page
      .locator('.child-card')
      .getByRole('button', { name: /保存修改/ })
      .click()
    expect((await request(page, query)).total).toBe(1)
    await form
      .locator('label')
      .filter({ hasText: /^值 \*/ })
      .locator('input')
      .fill('T2')
    await form
      .locator('label')
      .filter({ hasText: /^显示 \*/ })
      .locator('input')
      .fill('T立即保存行')
    await form
      .locator('.arco-checkbox')
      .filter({ hasText: /^输入后立刻保存$/ })
      .click()
    await form
      .locator('label')
      .filter({ hasText: /^显示 \*/ })
      .locator('input')
      .press('Enter')
    await expect.poll(async () => (await request(page, query)).total).toBe(2)
    await expect(
      form
        .locator('label')
        .filter({ hasText: /^值 \*/ })
        .locator('input'),
    ).toHaveValue('')
    await form.scrollIntoViewIfNeeded()
    await page.locator('.object-modal .arco-modal-body').evaluate((el) => {
      el.scrollLeft = 0
    })
    expect(await form.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    expect(
      await form.locator('.new-row-actions').evaluate((el) => el.scrollWidth - el.clientWidth),
    ).toBeLessThanOrEqual(0)
    await shot(page, 'children', width)
    const rows = (await request(page, query)).rows
    for (const row of rows)
      await request(page, '/data/sys_limitvalue/' + row.id, undefined, 'DELETE')
    await request(page, '/data/sys_limitvalue_group/' + group.id, undefined, 'DELETE')
  })
  test(`T16/T19 更多菜单及首页审批只读字段 ${width}`, async ({ page }) => {
    await login(page, width)
    const name = 'T-R2-approval-' + width + '-' + Date.now()
    const flow = await request(page, '/data/au_process', {
      name,
      sys_table_id: 973000,
      filterobj: JSON.stringify({ name }),
    })
    const phase = await request(page, '/data/au_phase', {
      name: name + '阶段',
      au_process_id: flow.id,
      orderno: 10,
      permit_num: 1,
    })
    await request(page, '/data/au_phase_user', {
      au_phase_id: phase.id,
      sys_user_id: 1,
    })
    const doc = await request(page, '/data/q4_test_document', {
      name,
      amount_cents: 100,
      description: '模板验收',
    })
    await request(page, '/d/actions', {
      action: 'submit',
      table: 'q4_test_document',
      id: doc.id,
      version: 1,
    })
    await page.getByRole('button', { name: '刷新待办', exact: true }).click()
    await page.getByRole('button', { name, exact: true }).click()
    const number = page.locator('.d-audit-modal [data-field-key="name"]')
    await expect(number.locator('.field-readonly')).toHaveText(name)
    await expect(number.locator('input, textarea, [contenteditable="true"]')).toHaveCount(0)
    await expect(page.getByRole('textbox', { name: '单据状态', exact: true })).toHaveAttribute(
      'readonly',
      '',
    )
    await expect(page.getByLabel('已提交印章')).toBeVisible()
    await expect(
      page.locator('.d-audit-modal').getByRole('button', { name: '保存', exact: true }),
    ).toHaveCount(0)
    await shot(page, 'audit', width)
    await page.getByLabel('审批批复', { exact: true }).fill('T通过')
    await page.getByRole('button', { name: '批准(A)', exact: true }).click()
    await expect(page.locator('.d-audit-modal .d-alert')).toContainText(
      '审批已通过，提交程序执行完成',
    )
    await expect(page.locator('.d-audit-modal')).toContainText('审核人：系统管理员')
    await page.locator('.d-audit-modal').getByRole('button', { name: '关闭', exact: true }).click()
    await menu(page, '列表显示配置')
    expect((await request(page, '/a/lists/sys_listuiconf/capabilities')).export).toBe(true)
    await expect(page.getByRole('button', { name: '更多操作', exact: true })).toBeEnabled()
    await page.getByRole('button', { name: '更多操作', exact: true }).hover()
    const actions = page.locator('.arco-dropdown-option')
    await expect(actions).toHaveText([
      '导出',
      '套打',
      '导入',
      '复制',
      '修改选中行',
      '修改结果集（批量修改）',
    ])
    await expect(actions.last()).toBeInViewport({ ratio: 1 })
    await shot(page, 'more', width)
    await actions.filter({ hasText: /^导出$/ }).click()
    const exported = page.locator('.a-more-modal')
    await expect(exported.getByRole('textbox', { name: '文件名', exact: true })).toHaveValue(
      /^SYS_LISTUICONF\d{8}$/,
    )
    const formats = exported.getByRole('group', { name: '文件类型', exact: true })
    await expect(formats.getByRole('button')).toHaveText([
      /Excel 97-2003\s*\.xls/,
      /Excel\s*\.xlsx/,
      /CSV\s*\.csv/,
      /文本\s*\.txt/,
    ])
    await expect(formats.getByRole('button', { name: /\.xlsx$/ })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await page.keyboard.press('Escape')
  })
}
