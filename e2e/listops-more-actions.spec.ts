import { publishMetadata, publishConfigurationChange, restoreMetadata } from './meta-publish'
import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { readFile } from 'node:fs/promises'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-a'
async function login(page: Page, landing = '表') {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  // The subsystem lands on its overview; the 表 list is opened from the sidebar.
  if (landing === '表') await openTables(page)
  await expect(page.getByRole('heading', { name: landing, exact: true })).toBeVisible()
  return (await (await page.request.get('/api/me')).json()).csrf as string
}
async function menu(page: Page, name: string) {
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, name)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem')
    .filter({ hasText: new RegExp('^▤' + name + '$') })
    .click()
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible()
}
async function create(page: Page, csrf: string, table: string, data: Record<string, unknown>) {
  const response = await page.request.post(`/api/data/${table}`, {
    headers: { 'X-XHSKY-CSRF': csrf },
    data,
  })
  expect(response.status()).toBe(201)
  await publishConfigurationChange(page, `/data/${table}`, 'POST')
  return (await response.json()).id as number
}
async function patch(
  page: Page,
  csrf: string,
  table: string,
  id: number,
  data: Record<string, unknown>,
) {
  const response = await page.request.patch(`/api/data/${table}/${id}`, {
    headers: { 'X-XHSKY-CSRF': csrf },
    data,
  })
  expect(response.status()).toBe(200)
  await publishConfigurationChange(page, `/data/${table}/${id}`, 'PATCH')
}
async function getRows(page: Page, table: string, name: string) {
  const response = await page.request.get(
    `/api/data/${table}?page_size=100&filter=${encodeURIComponent(JSON.stringify({ name }))}`,
  )
  expect(response.status()).toBe(200)
  return (await response.json()).rows as Record<string, unknown>[]
}
async function remove(page: Page, csrf: string, items: [string, number][]) {
  await restoreMetadata(page, async () => {
    for (const [table, id] of [...items].reverse()) {
      const response = await page.request.delete(`/api/data/${table}/${id}`, {
        headers: { 'X-XHSKY-CSRF': csrf },
      })
      expect(response.status()).toBe(200)
    }
  })
}
async function more(page: Page, label: string) {
  await page.getByRole('button', { name: '更多操作', exact: true }).first().hover()
  await page
    .locator('.arco-dropdown-option:visible')
    .filter({ hasText: new RegExp('^' + label + '$') })
    .click()
  await expect(page.locator('.a-more-modal')).toBeVisible()
}
function dialog(page: Page) {
  return page.locator('.a-more-modal')
}
async function close(page: Page) {
  await dialog(page)
    .locator('.a-dialog-footer')
    .getByRole('button', { name: '关闭', exact: true })
    .click()
}
async function filter(page: Page, name: string) {
  // Arco ignores clicks on a loading query button. Wait for the current list first.
  await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
  await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
    /arco-btn-loading/,
  )
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await expect(page.getByTestId('current-filter')).toContainText(name)
}
async function shot(page: Page, scene: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await page.screenshot({
      path: `${verify}/A-more-${scene}-${width}.png`,
      fullPage: !(await page.locator('.arco-modal:visible').count()),
      animations: 'disabled',
    })
    if (scene === 'import-errors' && width === 390) {
      const errors = dialog(page).getByRole('button', {
        name: '下载错误回报',
        exact: true,
      })
      await errors.scrollIntoViewIfNeeded()
      await expect(errors).toBeInViewport()
      await expect(dialog(page).locator('.io-errors')).toBeVisible()
      await page.screenshot({
        path: `${verify}/A-more-import-errors-bottom-390.png`,
        animations: 'disabled',
      })
    }
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}
const config = (name: string) => ({
  name,
  liststyle: 'TABLE',
  morestyle: 'NONE',
  columncount: 2,
  pagesize: 10,
  columnlengths: '100',
})

test('A 更多：CopyTo复制于、草稿零写入、保存、逐行选改、冻结结果集赋值', async ({ page }) => {
  const csrf = await login(page, '系统管理')
  const cleanup: [string, number][] = []
  try {
    for (const name of ['A2-copy-one', 'A2-copy-two'])
      cleanup.push(['sys_listuiconf', await create(page, csrf, 'sys_listuiconf', config(name))])
    await revealMenu(page, 'sys_listuiconf')
    await page.locator('aside [data-table="sys_listuiconf"]').last().click()
    await expect(page.getByRole('heading', { name: '列表显示配置', exact: true })).toBeVisible()
    await filter(page, 'A2-copy-')
    await page.locator('.ag-header-select-all').click()
    await more(page, '复制')
    const copy = page.locator('.multi-copy-modal:visible')
    const drafts = copy.locator('.copy-grid tbody tr')
    await expect(copy.getByText(/保存后才会新增 2 条记录/)).toBeVisible()
    await expect(drafts).toHaveCount(2)
    expect(await getRows(page, 'sys_listuiconf', 'A2-created-')).toHaveLength(0)
    await copy.getByText('重新选择来源', { exact: true }).click()
    const picker = page.locator('.arco-modal:visible').last()
    await picker.locator('.reference-conditions input').first().fill('A2-copy-')
    await picker.getByRole('button', { name: '查找', exact: true }).click()
    await picker.getByRole('button', { name: '添加全部', exact: true }).click()
    await expect(picker.locator('.reference-footer')).toContainText('包含 2 项')
    await picker.getByRole('button', { name: '确定', exact: true }).click()
    const reselected = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === '/api/a/lists/sys_listuiconf/plans/copy' &&
        response.request().method() === 'POST',
    )
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    const copyPlan = await reselected
    expect(copyPlan.ok(), await copyPlan.text()).toBe(true)
    await expect(drafts).toHaveCount(2)
    await expect(drafts.nth(0)).toContainText('A2-copy-')
    await expect(drafts.nth(1)).toContainText('A2-copy-')
    for (let i = 0; i < 2; i++)
      await drafts
        .nth(i)
        .getByRole('textbox', { name: '名称', exact: true })
        .fill('A2-created-' + i)
    expect(await getRows(page, 'sys_listuiconf', 'A2-created-')).toHaveLength(0)
    await shot(page, 'copy-draft')
    await copy.getByRole('button', { name: '保存并新增（2 条）', exact: true }).click()
    await expect(copy).toBeHidden()
    const created = await getRows(page, 'sys_listuiconf', 'A2-created-')
    expect(created).toHaveLength(2)
    for (const row of created) cleanup.push(['sys_listuiconf', Number(row.id)])
    await filter(page, 'A2-created-')
    await page.locator('.ag-header-select-all').click()
    await more(page, '修改选中行')
    await expect(dialog(page).getByRole('radio', { name: '统一赋值', exact: true })).toBeChecked()
    await dialog(page).getByText('逐行编辑', { exact: true }).click()
    const editRows = dialog(page).locator('.a-draft-table tbody tr')
    for (let i = 0; i < 2; i++)
      await editRows
        .nth(i)
        .locator('[aria-label="每页行数"] input')
        .fill(String(20 + i * 10))
    await dialog(page).getByRole('button', { name: '保存修改（2 条）', exact: true }).click()
    await expect(dialog(page).locator('.operation-outcome')).toContainText('成功 2')
    const edited = await getRows(page, 'sys_listuiconf', 'A2-created-')
    expect(edited.map((row) => Number(row.pagesize)).sort((a, b) => a - b)).toEqual([20, 30])
    await close(page)
    await more(page, '修改结果集（批量修改）')
    await dialog(page).getByRole('button', { name: '＋ 添加字段', exact: true }).click()
    await dialog(page).locator('[aria-label="修改字段"]').click()
    await page.locator('.arco-select-option:visible').getByText('每页行数', { exact: true }).click()
    await dialog(page).locator('[aria-label="每页行数"] input').fill('40')
    await dialog(page).getByRole('button', { name: '预览修改', exact: true }).click()
    await expect(
      dialog(page).getByRole('heading', {
        name: /将修改 2 条/,
      }),
    ).toBeVisible()
    const download = page.waitForEvent('download')
    await dialog(page).getByRole('button', { name: '下载完整预览' }).click()
    expect((await download).suggestedFilename()).toMatch(/\.(csv|xlsx)$/)
    await expect(dialog(page).getByRole('checkbox', { name: /后台执行/ })).toBeChecked()
    // The Playwright fixture has no worker. Execute this small plan synchronously.
    await dialog(page).getByText('后台执行（完成后通过消息通知）', { exact: true }).click()
    await shot(page, 'result-preview')
    const late = await create(page, csrf, 'sys_listuiconf', config('A2-created-late'))
    cleanup.push(['sys_listuiconf', late])
    await dialog(page).getByRole('button', { name: '确认修改 2 条', exact: true }).click()
    await expect(dialog(page).locator('.operation-outcome')).toContainText('找到 2，成功 2')
    const after = await getRows(page, 'sys_listuiconf', 'A2-created-')
    expect(after.map((row) => Number(row.pagesize)).sort((a, b) => a - b)).toEqual([10, 40, 40])
    await close(page)
  } finally {
    await remove(page, csrf, cleanup)
  }
})

test('A 更多：导入模板、表头映射、校验零写入、错误文件、部分成功与更新', async ({ page }) => {
  const csrf = await login(page)
  const cleanup: [string, number][] = []
  try {
    await menu(page, '列表显示配置')
    await more(page, '导入')
    const template = page.waitForEvent('download')
    await dialog(page).getByRole('button', { name: '下载模板' }).click()
    expect((await template).suggestedFilename()).toMatch(/\.xls$/)
    await expect(dialog(page).getByRole('button', { name: '校验预览', exact: true })).toBeDisabled()
    await expect(dialog(page).getByRole('button', { name: /^开始导入/ })).toBeDisabled()
    await dialog(page)
      .locator('input[type="file"]')
      .setInputFiles({
        name: 'input.csv',
        mimeType: 'text/csv',
        buffer: Buffer.from(
          'name,liststyle,morestyle,columncount,pagesize\nA2-import-good,TABLE,NONE,2,10\nA2-import-bad,TABLE,NONE,0,10\n',
        ),
      })
    await dialog(page).getByRole('button', { name: '校验预览', exact: true }).click()
    // Validation shows three counts: total, importable and errors.
    const result = dialog(page).locator('[aria-label="校验结果"]')
    await expect(result.locator('.io-stat').nth(0)).toContainText('2')
    await expect(result.locator('.io-stat').nth(1)).toContainText('1')
    await expect(result.locator('.io-stat').nth(2)).toContainText('1')
    expect(await getRows(page, 'sys_listuiconf', 'A2-import-')).toHaveLength(0)
    await shot(page, 'import-errors')
    // 下载错误回报 downloads the error file directly (no intermediate 下载文件 step).
    const errorDownload = page.waitForEvent('download')
    await dialog(page).getByRole('button', { name: '下载错误回报', exact: true }).click()
    const errorFile = await errorDownload
    const content = (await readFile((await errorFile.path())!)).toString('utf8')
    expect(content).toContain('A2-import-bad')
    expect(content).toContain('3,')
    expect(content).toContain('列数')
    await dialog(page).getByText('跳过错误行，只导入可导入的行', { exact: true }).click()
    await dialog(page)
      .getByRole('button', { name: /^开始导入/ })
      .click()
    await expect(dialog(page).locator('.operation-outcome')).toContainText('成功 1，失败 0，跳过 1')
    const rows = await getRows(page, 'sys_listuiconf', 'A2-import-')
    expect(rows).toHaveLength(1)
    const id = Number(rows[0]!.id)
    cleanup.push(['sys_listuiconf', id])
    await close(page)
    // A partially imported file retains its skipped rows until explicitly discarded.
    await expect(page.locator('.arco-modal-simple')).toContainText('放弃未保存的修改？')
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    await more(page, '导入')
    await dialog(page).locator('[aria-label="导入模式"]').click()
    await page
      .locator('.arco-select-option:visible')
      .filter({ hasText: '按主键/业务键更新' })
      .click()
    await dialog(page)
      .locator('input[type="file"]')
      .setInputFiles({
        name: 'update.csv',
        mimeType: 'text/csv',
        buffer: Buffer.from(`id,pagesize\n${id},44\n`),
      })
    await dialog(page).getByRole('button', { name: '校验预览', exact: true }).click()
    const summary = dialog(page).locator('[aria-label="校验结果"]')
    await expect(summary.locator('.io-stat').nth(0)).toContainText('1')
    await expect(summary.locator('.io-stat').nth(1)).toContainText('1')
    await dialog(page)
      .getByRole('button', { name: /^开始导入/ })
      .click()
    await expect(dialog(page).locator('.operation-outcome')).toContainText('成功 1')
    expect(Number((await getRows(page, 'sys_listuiconf', 'A2-import-good'))[0]!.pagesize)).toBe(44)
    await close(page)
  } finally {
    await remove(page, csrf, cleanup)
  }
})

test('A 更多：按原版导出到导出目录（CSV/XLS/XLSX、全部结果）、HTML套打与打印取消', async ({
  page,
}) => {
  const csrf = await login(page)
  const cleanup: [string, number][] = []
  try {
    for (let i = 0; i < 23; i++)
      cleanup.push([
        'sys_dw_tools',
        await create(page, csrf, 'sys_dw_tools', {
          name: `A2-export-${i.toString().padStart(2, '0')}`,
          sys_dw_link: 'https://example.invalid/tool',
        }),
      ])
    await menu(page, '下载工具')
    await expect(page.locator('.selection-note')).toHaveText('共 23 条')
    for (let i = 0; i < 2; i++) await page.locator('.ag-row .ag-selection-checkbox').nth(i).click()
    await more(page, '导出')
    // As the original 更多 → 导出: file name defaults to the table name and MMddHHmm, the
    // whole result is exported (selection is ignored) into the user's export directory.
    const filename = dialog(page).getByRole('textbox', { name: '文件名', exact: true })
    const formats = dialog(page).getByRole('group', { name: '文件类型', exact: true })
    await expect(filename).toHaveValue(/^SYS_DW_TOOLS\d{8}$/)
    await expect(dialog(page).getByLabel('分隔符', { exact: true })).toBeDisabled()
    await shot(page, 'export')
    const stamp = Date.now().toString(36).toUpperCase()
    const exported: string[] = []
    for (const ext of ['csv', 'xls', 'xlsx'] as const) {
      const name = `A2_EXPORT_${stamp}_${ext.toUpperCase()}`
      await filename.fill(name)
      const format = formats.getByRole('button', { name: new RegExp('\\.' + ext + '$') })
      await format.click()
      await expect(format).toHaveAttribute('aria-pressed', 'true')
      await dialog(page).getByRole('button', { name: '导出', exact: true }).click()
      await expect(dialog(page).locator('.artifact')).toContainText(`${name}.${ext} 23 条`)
      exported.push(`${name}.${ext}`)
      await close(page)
      await more(page, '导出')
    }
    await dialog(page).getByRole('button', { name: '查看导出目录', exact: true }).click()
    const directory = page.locator('.export-directory')
    for (const name of exported) await expect(directory).toContainText(name)
    await expect(directory).toContainText('全部空间 :200.00 MB')
    const csv = page.waitForEvent('download')
    await directory.getByRole('link', { name: exported[0]!, exact: true }).click()
    const text = (await readFile((await (await csv).path())!)).toString('utf8')
    const lines = text.split('\r\n')
    expect(lines[0]).toContain('工具名称')
    expect(lines.filter((line) => line.includes('A2-export-'))).toHaveLength(23)
    const xls = page.waitForEvent('download')
    await directory.getByRole('link', { name: exported[1]!, exact: true }).click()
    expect((await readFile((await (await xls).path())!)).subarray(0, 4).toString('hex')).toBe(
      'd0cf11e0',
    )
    const xlsx = page.waitForEvent('download')
    await directory.getByRole('link', { name: exported[2]!, exact: true }).click()
    expect((await readFile((await (await xlsx).path())!)).subarray(0, 2).toString()).toBe('PK')
    for (const name of exported) await directory.getByLabel('选择 ' + name).check()
    await directory.getByRole('button', { name: '删除', exact: true }).click()
    for (const name of exported) await expect(directory).not.toContainText(name)
    await directory.locator('.arco-modal-close-btn').click()
    await expect(directory).toBeHidden()
    // Nothing was generated in this dialog yet, so its footer offers 取消.
    await dialog(page)
      .locator('.a-dialog-footer')
      .getByRole('button', { name: '取消', exact: true })
      .click()
    await expect(dialog(page)).toBeHidden()
    await more(page, '套打')
    await expect(dialog(page)).toContainText('可用模板含自动打印模板（JRXML）与表格模板')
    const templateCreated = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === '/api/a/lists/sys_dw_tools/templates' &&
        response.request().method() === 'POST',
    )
    await dialog(page).getByRole('button', { name: '根据缺省主模板创建' }).click()
    const templateResponse = await templateCreated
    expect(templateResponse.status(), await templateResponse.text()).toBe(201)
    const templateId = Number((await templateResponse.json()).id)
    cleanup.push(['re_print_template', templateId])
    await expect(
      page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效', { exact: true }),
    ).toBeVisible()
    // The print dialog's footer offers 取消 (not 关闭).
    await dialog(page)
      .locator('.a-dialog-footer')
      .getByRole('button', { name: '取消', exact: true })
      .click()
    await expect(dialog(page)).toBeHidden()
    await publishMetadata(page)
    const savedTemplate = await page.request.get(`/api/data/re_print_template/${templateId}`)
    expect(savedTemplate.ok(), await savedTemplate.text()).toBe(true)
    const templateName = (await savedTemplate.json()).name as string
    await more(page, '套打')
    await dialog(page).getByLabel('打印模板').click()
    await page
      .locator('.arco-select-option:visible')
      .getByText(templateName, { exact: true })
      .click()
    await dialog(page).getByText('选中行（2）', { exact: true }).click()
    await dialog(page).getByText('记住此表打印设置', { exact: true }).click()
    await dialog(page).getByRole('button', { name: '生成预览', exact: true }).click()
    await expect(page.frameLocator('iframe[title="打印预览"]').locator('tbody tr')).toHaveCount(2)
    await shot(page, 'print-preview')
    const frame = page.frames().find((frame) => frame.url().includes('/api/a/files/'))
    expect(frame).toBeTruthy()
    await frame!.evaluate(() => {
      window.print = () => {
        document.body.dataset.printOpened = 'yes'
      }
    })
    await dialog(page).getByRole('button', { name: '打开打印对话框' }).click()
    await expect(page.frameLocator('iframe[title="打印预览"]').locator('body')).toHaveAttribute(
      'data-print-opened',
      'yes',
    )
    expect(await getRows(page, 'sys_dw_tools', 'A2-export-')).toHaveLength(23)
    await close(page)
    await menu(page, '表格套打模板')
    await expect(page.locator('.selection-note')).toContainText('共')
  } finally {
    await remove(page, csrf, cleanup)
  }
})

test('A 门户：三配置实际消费、TABLE/UL、查询分页截字、对象VIEW/EDIT与刷新缓存', async ({
  page,
}) => {
  const csrf = await login(page)
  const cleanup: [string, number][] = []
  try {
    for (let i = 0; i < 4; i++)
      cleanup.push([
        'sys_dw_tools',
        await create(page, csrf, 'sys_dw_tools', {
          name: `A2-portal-long-${i}`,
          sys_dw_link: 'https://example.invalid/' + i,
        }),
      ])
    const metadata = await (await page.request.get('/api/meta/sys_dw_tools')).json()
    const nameField = metadata.fields.find((field: { key: string }) => field.key === 'name')
    const data = await create(page, csrf, 'sys_listdataconf', {
      name: 'A2-portal-data',
      sys_table_id: metadata.id,
      mainurl: '/object?table=sys_dw_tools&id=@ID@',
      maintarget: '_self',
      columnmasks: '8',
      filter: '{"name":"A2-portal-"}',
      orderbycolumn_id: nameField.id,
      orderbyasc: 'Y',
    })
    cleanup.push(['sys_listdataconf', data])
    const ui = await create(page, csrf, 'sys_listuiconf', {
      ...config('A2-portal-ui'),
      columncount: 1,
      columnlengths: '8',
      pagesize: 2,
      showtitle: 'Y',
      searchbox: 'TOP',
      morestyle: 'BAR',
    })
    cleanup.push(['sys_listuiconf', ui])
    const object = await create(page, csrf, 'sys_objuiconf', {
      name: 'A2-portal-object',
      tableparamname: 'table',
      pkparamname: 'id',
      cols: 2,
      defaultaction: 'VIEW',
    })
    cleanup.push(['sys_objuiconf', object])
    const binding = await create(page, csrf, 'sys_portal', {
      name: 'A2-portal-binding',
      title: 'A2门户',
      dataconf_id: data,
      listuiconf_id: ui,
      objuiconf_id: object,
    })
    cleanup.push(['sys_portal', binding])
    await menu(page, '门户')
    const portalSelect = page.locator('.portal-select')
    await expect(portalSelect.locator('input')).toBeEnabled()
    await portalSelect.click()
    await page.locator('.arco-select-option:visible').getByText('A2门户', { exact: true }).click()
    await expect(page.locator('.portal-title')).toHaveText('A2门户')
    await expect(page.locator('.portal-table tbody tr')).toHaveCount(2)
    await expect(page.locator('.portal-table tbody td').first()).toHaveText('A2-porta…')
    await expect(page.getByLabel('门户搜索')).toBeVisible()
    await shot(page, 'portal-table')
    await page.locator('.portal-card .arco-pagination-item-next').click()
    await expect(page.locator('.portal-card .arco-pagination-item-active')).toHaveText('2')
    await patch(page, csrf, 'sys_listuiconf', ui, {
      liststyle: 'UL',
      showtitle: 'N',
      searchbox: 'BOTH',
      morestyle: 'TEXT_RIGHT',
      columnlengths: '3',
    })
    await page.getByRole('button', { name: '刷新门户', exact: true }).click()
    await expect(page.locator('.portal-list')).toBeVisible()
    await expect(page.locator('.portal-title')).toHaveCount(0)
    await expect(page.getByLabel('门户底部搜索')).toBeVisible()
    await shot(page, 'portal-ul')
    await page.getByLabel('门户搜索', { exact: true }).fill('long-0')
    await page
      .locator('.portal-search')
      .first()
      .getByRole('button', { name: '查找', exact: true })
      .click()
    await expect(page.locator('.portal-list li')).toHaveCount(1)
    await page.locator('.portal-list button').first().click()
    await expect(page.locator('.portal-object-fields')).toHaveAttribute('data-columns', '2')
    await expect(
      page.locator('.a-portal-object').getByRole('button', { name: '保存', exact: true }),
    ).toHaveCount(0)
    await expect(page.locator('.portal-object-fields [data-field-key="name"]')).toContainText(
      'A2-portal-long-0',
    )
    await shot(page, 'portal-object-view')
    await page
      .locator('.a-portal-object .object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await patch(page, csrf, 'sys_objuiconf', object, {
      cols: 4,
      defaultaction: 'EDIT',
    })
    await page.getByRole('button', { name: '刷新门户', exact: true }).click()
    await page.locator('.portal-list button').first().click()
    await expect(page.locator('.portal-object-fields')).toHaveAttribute('data-columns', '4')
    await expect(
      page.locator('.a-portal-object').getByRole('button', { name: '保存', exact: true }),
    ).toBeVisible()
    await expect(page.locator('.portal-object-fields [data-field-key="name"] input')).toHaveValue(
      'A2-portal-long-0',
    )
    await shot(page, 'portal-object-edit')
    await page
      .locator('.a-portal-object .object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await menu(page, '列表显示配置')
    await filter(page, 'A2-portal-ui')
    await page.getByRole('button', { name: `打开记录 ${ui}`, exact: true }).click()
    await page
      .locator('.object-modal .object-toolbar')
      .getByRole('button', { name: '刷新缓存', exact: true })
      .click()
    await expect(page.getByText('配置缓存已刷新', { exact: true })).toBeVisible()
    await page
      .locator('.object-modal .object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
  } finally {
    await remove(page, csrf, cleanup)
  }
})
