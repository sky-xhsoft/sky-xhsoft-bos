import { publishConfigurationChange } from './meta-publish'
import { revealMenu } from './menu'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR!
const entries = [
  ['批注查看', 'au_comments', 2, false],
  ['审核意见', 'au_pi_user', 3, false],
  ['工作流定义', 'au_process', 4, true],
  ['快速工作流定义', 'au_process_tpl', 4, true],
  ['阶段审核人', 'au_phase_user', 4, true],
  ['工作流阶段定义', 'au_phase', 11, true],
] as const
async function login(page: Page) {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('link', { name: 'XH-SKY 首页', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
}
async function menu(page: Page, label: string) {
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, label)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: new RegExp('^▤' + label + '$') })
    .click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
function field(page: Page, label: string, scope = '.object-modal .object-form') {
  return page.locator(scope + ' label').filter({
    has: page.locator(':scope > span').filter({
      hasText: new RegExp('^' + label + '\\s*(?:\\*)?\\s*(?:只读)?$'),
    }),
  })
}
/** Original AK box: type, then pick the suggestion (code + description). */
async function choose(page: Page, control: Locator, search: string, option = search) {
  const box = control.getByRole('combobox')
  await box.fill(search)
  await control.getByRole('option').filter({ hasText: option }).first().click()
  await expect(control.getByRole('listbox')).toHaveCount(0)
  await expect(page.locator('.field-error:visible')).toHaveCount(0)
}
async function capture(page: Page, name: string, width: number) {
  await expect(page.locator('.arco-message')).toHaveCount(0)
  await page.screenshot({
    path: `${verify}/D-${name}-${width}.png`,
    fullPage: !(await page.locator('.arco-modal:visible').count()),
    animations: 'disabled',
  })
}
async function api(page: Page, path: string, method = 'GET', body?: unknown) {
  const result = await page.evaluate(
    async ({ path, method, body }) => {
      const user = await (await fetch('/api/me')).json()
      const response = await fetch('/api' + path, {
        method,
        headers: {
          'Content-Type': 'application/json',
          'X-XHSKY-CSRF': user.csrf,
        },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
      return { status: response.status, data: await response.json() }
    },
    { path, method, body },
  )
  await publishConfigurationChange(page, path, method)
  return result
}
test('D 六入口：顺序、条件、默认可用、只读能力、1440 / 390', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await login(page)
  // 工作流 is a category of 系统管理 (2026-11-14): its entries in order.
  await revealMenu(page, entries[0][1])
  const menus = page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: '▤' })
    .filter({ visible: true })
    .filter({ hasText: new RegExp('^▤(' + entries.map(([label]) => label).join('|') + ')$') })
  await expect(menus).toHaveText(entries.map(([label]) => '▤' + label))
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    for (const [label, table, conditions, writable] of entries) {
      await menu(page, label)
      await expect(page.locator('.query-field')).toHaveCount(conditions)
      await expect(page.getByTestId('current-filter')).toContainText('可用 = Y')
      await expect(page.getByRole('button', { name: '＋ 新增', exact: true })).toHaveCount(
        writable ? 1 : 0,
      )
      await expect(page.getByRole('switch', { name: '编辑模式', exact: true })).toHaveCount(
        writable ? 1 : 0,
      )
      if (!writable || table === 'au_process_tpl')
        await expect(page.getByRole('button', { name: '删除', exact: true })).toHaveCount(0)
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true)
      await capture(page, table, width)
    }
  }
  expect(errors).toEqual([])
})
test('D 定义主从：四列对象、固定父键、阶段校验与审核人', async ({ page }) => {
  await login(page)
  const relation = (await api(page, '/data/sys_refbytable/487')).data
  expect((await api(page, '/data/sys_refbytable/487', 'PATCH', { inlinemode: 'NP' })).status).toBe(
    200,
  )
  try {
    await menu(page, '工作流定义')
    await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
    const name = 'D浏览器流程-' + Date.now()
    await field(page, '名称').locator('input').fill(name)
    await choose(page, field(page, '表'), 'SYS_TABLE')
    await page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
    await expect(page.getByRole('heading', { name: '编辑工作流定义', exact: true })).toBeVisible()
    await expect(
      page
        .locator('.object-sections')
        .getByRole('tab')
        .filter({ hasText: '工作流阶段定义' })
        .first(),
    ).toBeVisible()
    const layout = await page
      .locator('.object-form .group-fields')
      .first()
      .evaluate((element) => getComputedStyle(element).gridTemplateColumns.split(' ').length)
    expect(layout).toBe(4)
    await capture(page, 'process-object', 1440)
    await page
      .locator('.object-sections')
      .getByRole('tab')
      .filter({ hasText: '工作流阶段定义' })
      .click()
    await page.locator('.child-card').getByRole('button', { name: '＋ 新增', exact: true }).click()
    await expect(
      page.getByRole('heading', { name: '新增工作流阶段定义', exact: true }),
    ).toBeVisible()
    const fixedProcess = page.locator('.record-modal:visible [data-field-key="au_process_id"]')
    await expect(fixedProcess.getByRole('link', { name: name + ' ↗', exact: true })).toBeVisible()
    await expect(fixedProcess.locator('input')).toHaveCount(0)
    await field(page, '名称')
      .locator('input')
      .fill(name + '阶段')
    await field(page, '序号').locator('input').fill('0')
    await field(page, '最少批准人数').locator('input').fill('1')
    await page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
    await expect(page.locator('.error-alert')).toContainText('序号必须为正整数')
    await field(page, '序号').locator('input').fill('10')
    await page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
    await expect(
      page.getByRole('heading', { name: '编辑工作流阶段定义', exact: true }),
    ).toBeVisible()
    const phaseTable = page.locator('.record-modal:visible [data-field-key="virtual_131109"]')
    await expect(phaseTable.locator('.field-readonly')).toHaveText('SYS_TABLE')
    await expect(phaseTable.locator('input')).toHaveCount(0)
    await capture(page, 'phase-object', 1440)
    await page
      .locator('.object-sections')
      .getByRole('tab')
      .filter({ hasText: '阶段审核人' })
      .click()
    await page.locator('.child-card').getByRole('button', { name: '新增行', exact: true }).click()
    const newRow = page.locator('.new-row-form')
    await choose(
      page,
      newRow
        .locator('label')
        .filter({ hasText: /^审核人/ })
        .first(),
      '系统管理员',
    )
    await newRow.getByRole('button', { name: '保存行', exact: true }).click()
    await expect(
      page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效', { exact: true }),
    ).toBeVisible()
    await expect(page.locator('.child-card .ag-row').first()).toContainText('系统管理员')
    await page.setViewportSize({ width: 390, height: 1000 })
    await capture(page, 'phase-object', 390)
    await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
    await expect(page.getByRole('heading', { name: '编辑工作流定义', exact: true })).toBeVisible()
    await capture(page, 'process-object', 390)
  } finally {
    expect(
      (await api(page, '/data/sys_refbytable/487', 'PATCH', { inlinemode: relation.inlinemode }))
        .status,
    ).toBe(200)
  }
})
test('D 模板：保存与生成分开、创建回执、关闭刷新、重复与只读入口', async ({ page }) => {
  await login(page)
  await menu(page, '快速工作流定义')
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  const name = 'D浏览器模板-' + Date.now()
  await field(page, '名称').locator('input').fill(name)
  await choose(page, field(page, '表'), 'SYS_TABLE')
  await expect(field(page, '进入流程时')).toContainText('待批')
  await page.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
  await expect(page.getByRole('heading', { name: '编辑快速工作流定义', exact: true })).toBeVisible()
  await expect(
    page.locator('.object-toolbar').getByRole('button', { name: '删除对象' }),
  ).toHaveCount(0)
  const query = encodeURIComponent(JSON.stringify({ name }))
  expect((await api(page, `/data/au_process?filter=${query}`)).data.total).toBe(0)
  const tableDescription = page.locator('.record-modal:visible [data-field-key="virtual_131060"]')
  await expect(tableDescription.locator('.field-readonly')).toHaveText('表')
  await expect(tableDescription.locator('input')).toHaveCount(0)
  await capture(page, 'template-object', 1440)
  await page.setViewportSize({ width: 390, height: 1000 })
  await capture(page, 'template-object', 390)
  await page.getByRole('button', { name: '创建工作流', exact: true }).click()
  const result = page.locator('.arco-modal:visible').last()
  await expect(result).toContainText('创建了与当前模板同名的工作流。当前模板被保留')
  await result.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.locator('.object-modal')).toHaveCount(0)
  const rows = (await api(page, `/data/au_process?filter=${query}`)).data
  expect(rows.total).toBe(1)
  expect(
    (
      await api(
        page,
        `/data/au_phase?filter=${encodeURIComponent(JSON.stringify({ au_process_id: rows.rows[0].id }))}`,
      )
    ).data.total,
  ).toBe(1)
  const templates = (await api(page, `/data/au_process_tpl?filter=${query}`)).data
  expect(templates.total).toBe(1)
  await page.setViewportSize({ width: 1440, height: 1000 })
  await page.locator('.query-field').filter({ hasText: /^名称/ }).locator('input').fill(name)
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await page
    .getByRole('button', {
      name: `打开记录 ${templates.rows[0].id}`,
      exact: true,
    })
    .click()
  await page.getByRole('button', { name: '创建工作流', exact: true }).click()
  await expect(page.locator('.error-alert')).toContainText('同名工作流或阶段已存在')
  await page.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await menu(page, '审核意见')
  expect((await api(page, '/data/au_pi_user', 'POST', {})).status).toBe(403)
  await menu(page, '批注查看')
  expect((await api(page, '/data/au_comments/1', 'PATCH', { content: '越权' })).status).toBe(403)
})
