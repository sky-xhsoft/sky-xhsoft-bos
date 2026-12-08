import { crmReports } from './crm-fixture'
import { join } from 'node:path'
import {
  expect,
  test,
  type Locator,
  type Page,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
import { openReportResult, reportWorker } from './report-results'
import { publishMetadata, restoreMetadata } from './meta-publish'

reportWorker()

const categoryTable = 're_v_cxtab_category'
const templateTable = 're_v_cxtab'
const dimensionTable = 're_cxtab_dimension'
const factTable = 're_cxtab_fact'
const maintenanceEntries = [
  [categoryTable, '报表类别'],
  [templateTable, '报表模板'],
  [dimensionTable, '维度定义'],
  [factTable, '度量定义'],
  ['re_query', '多维查询'],
  ['re_print_template', '表格套打模板'],
  ['re_report', '自动打印模板'],
] as const

async function login(page: Page, width: number) {
  await page.setViewportSize({ width, height: 1000 })
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}

async function menus(page: Page) {
  const response = await page.request.get('/api/menu')
  expect(response.ok()).toBeTruthy()
  return (await response.json()) as {
    table: string
    label: string
    category: string
    category_id: number
    module: number
    subsystem_id: number
  }[]
}

async function openMenu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

async function shot(page: Page, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
    .toBe(0)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: join(process.env.VERIFY_DIR!, `CX-13-${name}-${width}.png`),
    animations: 'disabled',
  })
}

async function openAnalysisMenu(page: Page, table: string, label: string) {
  const mobile = page.getByRole('button', { name: '展开菜单', exact: true })
  if (await mobile.isVisible()) await mobile.click()
  const leaf = page.locator(`aside [data-table="${table}"]`)
  if (!(await leaf.isVisible())) await page.locator('[data-menu-groups~="3-159"]').click()
  await leaf.click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}

async function chooseOption(page: Page, object: Locator, key: string, label: string) {
  await object.locator(`[data-field-key="${key}"] .arco-select`).click()
  await page.locator('.arco-select-option:visible').getByText(label, { exact: true }).click()
}

async function deleteRow(page: Page, table: string, id: number) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.delete(`/api/data/${table}/${id}`, {
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
}

function field(object: Locator, key: string) {
  return object.locator(`[data-field-key="${key}"] input`)
}

async function selectReference(object: Locator, key: string, code: string) {
  const control = object.locator(`[data-field-key="${key}"]`)
  const input = control.getByRole('combobox')
  await input.fill(code)
  await control.getByRole('option').filter({ hasText: code }).first().click()
  await expect(control.getByRole('listbox')).toHaveCount(0)
  await expect(control.locator('.reference-jump')).toBeVisible()
}

async function saveNew(page: Page, button: Locator, table: string) {
  const saved = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === '/api/data/' + table &&
      response.request().method() === 'POST',
  )
  await button.click()
  const response = await saved
  expect(response.status(), await response.text()).toBe(201)
  return (await response.json()) as { id: number }
}

async function closeObject(object: Locator) {
  await object.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
}

async function waitForListRow(page: Page, id: number) {
  await expect(page.getByRole('button', { name: `打开记录 ${id}`, exact: true })).toBeVisible()
}

for (const width of [1440, 390]) {
  test(`CX2-9 移动维护类别后仍在报表分析运行 CRM 报表 ${width}`, async ({ page }) => {
    await login(page, width)
    const me = await (await page.request.get('/api/me')).json()
    const reports = crmReports()
    const funnel = `ba_report_${reports['销售漏斗']}`
    const distribution = `ba_report_${reports['客户分布']}`
    const categoryPath = '/api/data/sys_tablecategory/159'
    const initialCategory = await page.request.get(categoryPath)
    expect(initialCategory.ok(), await initialCategory.text()).toBeTruthy()
    const { sys_subsystem_id: originalSubsystem } = await initialCategory.json()
    async function moveCategory(sys_subsystem_id: number) {
      const response = await page.request.patch(categoryPath, {
        data: { sys_subsystem_id },
        headers: { 'X-XHSKY-CSRF': me.csrf },
      })
      expect(response.ok(), await response.text()).toBeTruthy()
    }
    try {
      await moveCategory(1)
      await publishMetadata(page)
      await page.reload()
      const entries = await menus(page)
      const maintenance = maintenanceEntries.map(([table]) => table)
      expect(entries.filter((entry) => entry.category_id === 159)).toEqual(
        maintenance.map((table) =>
          expect.objectContaining({ table, module: 1, subsystem_id: 1, category: '报表分析' }),
        ),
      )
      expect(entries.filter((entry) => entry.module === 3)).toEqual(
        expect.arrayContaining(
          Object.values(reports)
            .map((id) => `ba_report_${id}`)
            .map((table) =>
              expect.objectContaining({ table, subsystem_id: 3, category: '客户关系分析' }),
            ),
        ),
      )
      expect(
        entries.filter((entry) => entry.category_id === 150099).map((entry) => entry.table),
      ).toEqual([
        'sys_option',
        // SYS_OPTION_GROUP (1056) shares the personal-option category.
        'sys_option_group',
        'sys_listdataconf',
        'sys_listuiconf',
        'sys_objuiconf',
        'sys_dw_tools',
        'sys_portal',
        'mu_favorite',
        'u_favorite',
      ])

      await openMenu(page, funnel)
      await expect(page.getByRole('combobox', { name: '当前模板' })).toHaveValue(
        String(reports['销售漏斗']),
      )
      await revealMenu(page, funnel)
      const sidebar = page.locator('aside')
      await expect(sidebar.locator(`[data-table="${distribution}"]`)).toBeVisible()
      await expect(sidebar.locator('[data-menu-groups~="3-159"]')).toHaveCount(0)
      await page.screenshot({
        path: join(process.env.VERIFY_DIR!, `CX2-9-run-menu-${width}.png`),
        animations: 'disabled',
      })
      await openMenu(page, categoryTable)
      await expect(page.getByRole('gridcell', { name: '客户关系分析', exact: true })).toBeVisible()
      await revealMenu(page, categoryTable)
      for (const table of maintenance)
        await expect(sidebar.locator(`[data-table="${table}"]`)).toBeVisible()
      await expect(sidebar.locator('[data-table^="ba_report_"]')).toHaveCount(0)
      await page.screenshot({
        path: join(process.env.VERIFY_DIR!, `CX2-9-maintenance-menu-${width}.png`),
        animations: 'disabled',
      })
    } finally {
      await restoreMetadata(page, () => moveCategory(originalSubsystem))
    }
  })

  test(`配置类别、模板、维度、度量及参数后重载并生成 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await login(page, width)
    const name = `CX2报表${width}-${Date.now()}`
    const object = page.locator('.object-modal:visible').last()
    const saveObject = object
      .locator('.object-toolbar')
      .getByRole('button', { name: '保存', exact: true })
    const create = page
      .locator('.template-toolbar')
      .getByRole('button', { name: '＋ 新增', exact: true })
    const entries = await menus(page)
    expect(
      entries.filter((item) => item.category_id === 159).map((item) => [item.table, item.label]),
    ).toEqual(maintenanceEntries)
    expect(entries.filter((item) => item.category_id === 170900)).toEqual([])
    for (const [table] of maintenanceEntries)
      expect(entries.filter((item) => item.table === table)).toHaveLength(1)
    expect(entries.some((item) => item.table === 'ad_cxtab')).toBe(false)
    await page.getByRole('button', { name: '报表分析', exact: true }).first().click()
    const cleanup: { table: string; id: number }[] = []
    try {
      await openAnalysisMenu(page, categoryTable, '报表类别')
      await create.click()
      await field(object, 'name').fill(name)
      const category = await saveNew(page, saveObject, categoryTable)
      cleanup.unshift({ table: categoryTable, id: category.id })
      await expect(object.getByRole('tab', { name: /报表模板/ })).toHaveCount(0)
      await shot(page, 'category-form', width)
      await closeObject(object)
      await waitForListRow(page, category.id)
      await shot(page, 'category-list', width)

      await openAnalysisMenu(page, templateTable, '报表模板')
      await create.click()
      await field(object, 'name').fill(name)
      await selectReference(object, 're_cxtab_category_id', name)
      await selectReference(object, 'sys_table_id', 'CRM_OPPORTUNITY')
      await selectReference(object, 'sys_processqueue_id', 'LOCAL_MESSAGES')
      const template = await saveNew(page, saveObject, templateTable)
      cleanup.unshift({ table: templateTable, id: template.id })
      const menuKey = 'ba_report_' + template.id
      const runtime = page.getByTestId('ba-runtime')
      await expect(object.locator('[data-field-key="pre_procedure"]')).toContainText('只读')
      await expect(
        object.getByRole('tab').filter({ hasText: /参数定义|关联表|报表模板语句|报表模板下载/ }),
      ).toHaveText([/参数定义/, /关联表/, /报表模板语句/, /报表模板下载/])
      await expect(object.getByRole('tab', { name: /维度定义|度量定义/ })).toHaveCount(0)
      await object.getByRole('button', { name: '运行报表', exact: true }).click()
      await expect(runtime).toContainText('新建或修改的报表定义须重新装载系统结构后生效')
      await page.locator('.arco-modal:visible').last().locator('.arco-modal-close-btn').click()
      await shot(page, 'template-form', width)

      await object.getByRole('tab', { name: /参数定义/ }).click()
      await object
        .locator('.child-card')
        .getByRole('button', { name: '＋ 新增', exact: true })
        .click()
      const parameterForm = object.locator('.new-row-form')
      await field(parameterForm, 'name').fill('OPPORTUNITY_NAME')
      await field(parameterForm, 'description').fill('自定义商机名称')
      await field(parameterForm, 'defaultvalue').fill('测试商机')
      await selectReference(parameterForm, 'sys_column_id', 'CRM_OPPORTUNITY.NAME')
      const parameterRow = await saveNew(
        page,
        parameterForm.getByRole('button', { name: '保存行', exact: true }),
        're_cxtab_jpara',
      )
      cleanup.unshift({ table: 're_cxtab_jpara', id: parameterRow.id })
      await expect(field(parameterForm, 'name')).toHaveValue('')
      await closeObject(object)
      await waitForListRow(page, template.id)
      await shot(page, 'template-list', width)

      await openAnalysisMenu(page, dimensionTable, '维度定义')
      await create.click()
      await selectReference(object, 're_cxtab_id', name)
      await field(object, 'columnlink').fill('CRM_OPPORTUNITY.NAME')
      await field(object, 'description').fill('商机名称')
      await chooseOption(page, object, 'position_', '列')
      const dimension = await saveNew(page, saveObject, dimensionTable)
      cleanup.unshift({ table: dimensionTable, id: dimension.id })
      await expect(object.locator('[data-field-key="columnlink"]')).toContainText('只读')
      await shot(page, 'dimension-form', width)
      await closeObject(object)
      await waitForListRow(page, dimension.id)
      await shot(page, 'dimension-list', width)

      await openAnalysisMenu(page, factTable, '度量定义')
      await create.click()
      await selectReference(object, 're_cxtab_id', name)
      await field(object, 'description').fill('商机金额合计')
      await selectReference(object, 'sys_column_id', 'CRM_OPPORTUNITY.MANUAL_AMOUNT')
      await chooseOption(page, object, 'function_', '累计')
      await chooseOption(page, object, 'valueformat', '整数(12)')
      const fact = await saveNew(page, saveObject, factTable)
      cleanup.unshift({ table: factTable, id: fact.id })
      await shot(page, 'fact-form', width)
      await closeObject(object)
      await waitForListRow(page, fact.id)
      await shot(page, 'fact-list', width)

      expect((await menus(page)).some((entry) => entry.table === menuKey)).toBe(false)
      expect(
        (
          await page.request.get(`/api/e/config/templates/${template.id}/definition?published=1`)
        ).status(),
      ).toBe(403)
      await page.getByRole('button', { name: /未发布的结构修改 · 重新装载/ }).click()
      const publication = page.locator('.arco-modal:visible').last()
      await publication.getByRole('button', { name: '校验并重新装载', exact: true }).click()
      await publication.getByRole('button', { name: '确认重新装载', exact: true }).click()
      await expect(publication).toContainText('校验通过，已重新装载系统结构')
      await expect(publication).toContainText('有 0 处未发布的结构修改')
      await shot(page, 'publication', width)
      await publication.locator('.arco-modal-close-btn').click()

      // The managed field action is authorized against the published template record.
      await openAnalysisMenu(page, templateTable, '报表模板')
      await page.getByRole('button', { name: `打开记录 ${template.id}`, exact: true }).click()
      await object.getByRole('button', { name: '定义维度和度量', exact: true }).click()
      const designer = page.locator('.ba-definition-dialog:visible')
      await expect(designer).toContainText(/事实表 CRM_OPPORTUNITY/i)
      await expect(designer).toContainText('商机名称')
      await expect(designer).toContainText('商机金额合计')
      await designer.getByRole('button', { name: '取消', exact: true }).click()
      await closeObject(object)

      await openMenu(page, menuKey)
      const parameter = runtime.getByRole('textbox', { name: '自定义商机名称', exact: true })
      await expect(parameter).toHaveValue('测试商机')
      await runtime.getByRole('button', { name: '多维数据表', exact: true }).click()
      const frame = await openReportResult(page)
      await expect(frame.getByText(/事实数据 1 行/)).toBeVisible()
      const result = frame.getByTestId('ba-result')
      await expect(result).toContainText('测试商机')
      await expect(result).toContainText('100')
      await expect(result).toContainText('合计')
      await expect(runtime.getByRole('button', { name: '快速导出', exact: true })).toBeDisabled()
      await shot(page, 'custom-result', width)
    } finally {
      await restoreMetadata(page, async () => {
        for (const { table, id } of cleanup) await deleteRow(page, table, id)
      })
    }
  })
}
