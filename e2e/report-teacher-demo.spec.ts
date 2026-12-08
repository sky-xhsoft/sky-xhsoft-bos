import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { crmItem, crmQuoteTemplate, crmReports, crmRows } from './crm-fixture'
import { revealMenu } from './menu'
import { e2eSQL } from './meta-publish'
import { closeReportResult, openReportResult, reportWorker } from './report-results'

reportWorker()

let originalGrant: string
const templateGrant = 'group_id=1 and sys_directory_id=170911'
test.beforeEach(() => {
  originalGrant = e2eSQL(
    `select coalesce(jsonb_agg(to_jsonb(p)),'[]') from b_groupperm p where ${templateGrant}`,
  )
  e2eSQL(`insert into b_groupperm(group_id,sys_directory_id,permission) values(1,170911,19)
           on conflict(group_id,sys_directory_id) do update set permission=b_groupperm.permission|16`)
})
test.afterEach(() => {
  e2eSQL(`delete from b_groupperm where ${templateGrant};
           insert into b_groupperm select * from jsonb_populate_recordset(null::b_groupperm,'${originalGrant.replaceAll("'", "''")}');`)
})

async function open(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

for (const width of [1440, 390]) {
  test(`CX-14 客户分布报表、统计导出和两类打印 ${width}`, async ({ page }) => {
    test.setTimeout(100000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    async function shot(name: string) {
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
        .toBe(0)
      await page.screenshot({
        path: join(process.env.VERIFY_DIR!, `CX-14-${name}-${width}.png`),
        animations: 'disabled',
      })
    }

    await page.getByRole('button', { name: '报表分析', exact: true }).first().click()
    await open(page, 're_v_cxtab_category')
    await expect(page.getByRole('gridcell', { name: '客户关系分析', exact: true })).toBeVisible()
    await shot('category')
    const menu = await (await page.request.get('/api/menu')).json()
    expect(new Set(menu.map((entry: { table: string }) => entry.table)).size).toBe(menu.length)
    expect(menu).not.toContainEqual(expect.objectContaining({ table: 'ad_cxtab' }))
    expect(menu).not.toContainEqual(expect.objectContaining({ category_id: 170900 }))
    for (const table of [
      're_v_cxtab_category',
      're_v_cxtab',
      're_cxtab_dimension',
      're_cxtab_fact',
      're_query',
      're_report',
    ]) {
      expect(menu.filter((entry: { table: string }) => entry.table === table)).toHaveLength(1)
    }
    const reports = crmReports()
    expect(menu.filter((entry: { category: string }) => entry.category === '客户关系分析')).toEqual(
      expect.arrayContaining(
        Object.entries(reports).map(([label, id]) =>
          expect.objectContaining({ table: `ba_report_${id}`, label }),
        ),
      ),
    )
    const distribution = `ba_report_${reports['客户分布']}`
    for (const url of [
      '/api/data/sys_table/172010',
      '/api/data/sys_directory/172011',
      '/api/data/sys_tablecategory/170900',
    ]) {
      expect((await page.request.get(url)).status()).toBe(404)
    }

    const runtime = page.getByTestId('ba-runtime')
    const run = runtime.getByRole('button', { name: '多维数据表', exact: true })
    await open(page, distribution)
    const templates = runtime.getByRole('combobox', { name: '当前模板' })
    await expect(templates.locator('option')).toHaveText(['客户分布'])
    await expect(templates).toHaveValue(String(reports['客户分布']))
    await expect(runtime.getByRole('button', { name: '添加过滤' })).toHaveCount(0)
    await runtime.getByRole('button', { name: '收藏夹', exact: true }).click()
    expect(await (await page.request.get('/api/favorites')).json()).toContainEqual(
      expect.objectContaining({ table: distribution }),
    )
    await runtime.getByRole('textbox', { name: '客户名称', exact: true }).fill('夹具客户甲')
    await runtime.getByRole('button', { name: '销售团队多选过滤', exact: true }).click()
    const teamPicker = page.locator('.reference-modal:visible')
    for (const team of ['测试销售团队', '测试销售二组'])
      await teamPicker.getByRole('row').filter({ hasText: team }).locator('.arco-checkbox').click()
    await shot('CX15-reference-filter')
    await teamPicker.getByRole('button', { name: '确定', exact: true }).click()
    await expect(runtime.getByRole('textbox', { name: '销售团队', exact: true })).toHaveValue(
      /测试销售团队/,
    )
    await shot('CX15-conditions')
    await run.click()
    let frameResult = await openReportResult(page)
    await expect(frameResult.getByText(/事实数据 1 行/)).toBeVisible()
    let result = frameResult.getByTestId('ba-result')
    for (const text of ['TECH', 'A', '总计', '1']) await expect(result).toContainText(text)
    await expect(page.getByText('已提交多维数据表任务', { exact: true })).toBeHidden()
    await expect(page.getByText('已加入我的收藏夹', { exact: true })).toBeHidden()
    const completion = page.locator('.notification-card').filter({ hasText: '已完成：已生成' })
    if (await completion.isVisible())
      await completion.locator('.arco-notification-close-btn').click()
    const panel = frameResult.getByTestId('pivot-available')
    const zone = (axis: string) => frameResult.getByTestId('pivot-' + axis)
    const fieldIn = (axis: string, field: string) =>
      zone(axis).locator(`[data-dimension="${field}"]`)
    const idle = () =>
      expect(frameResult.locator('.pivot-results')).toHaveAttribute('aria-busy', 'false')
    const axisLabels = {
      rows: '行维度',
      columns: '列维度',
      pages: '页维度',
      measures: '数据区',
      available: '可用字段',
    }
    type Axis = keyof typeof axisLabels
    const pressTool = (name: string) =>
      frameResult.getByRole('button', { name, exact: true }).click()
    const move = async (field: string, from: Axis, to: Axis, before?: string, capture = false) => {
      const source = fieldIn(from, field)
      if (width === 1440) {
        const handle = source.locator('.field-handle')
        await handle.scrollIntoViewIfNeeded()
        const start = (await handle.boundingBox())!
        const end = (await (before ? fieldIn(to, before) : zone(to)).boundingBox())!
        await page.mouse.move(start.x + start.width / 2, start.y + start.height / 2)
        await page.mouse.down()
        await page.mouse.move(end.x + (before ? 4 : end.width - 8), end.y + end.height / 2, {
          steps: 14,
        })
        await expect(zone(to)).toHaveClass(/drop-axis/)
        if (capture) {
          await expect(zone(to).locator('.pivot-insertion')).toBeVisible()
          await expect(page.locator('.pivot-drag-ghost')).toHaveText(field)
          await shot('CX18-drag-insertion')
        }
        await page.mouse.up()
      } else {
        await source.locator('.field-menu-trigger').click()
        const choice = to === 'available' ? '移除字段' : '移到' + axisLabels[to]
        if (capture) await shot('CX18-move-menu')
        await page.getByRole('button', { name: choice, exact: true }).click()
      }
      await expect(fieldIn(to, field)).toBeVisible()
      if (to === 'available') await expect(fieldIn(from, field)).toHaveCount(0)
      await idle()
    }

    await pressTool('字段列表')
    await expect(panel).toBeHidden()
    await pressTool('字段列表')
    await expect(panel).toBeVisible()
    await page.getByRole('button', { name: '最大化', exact: true }).click()
    const fullscreen = page.locator('.pivot-preview-modal.arco-modal-fullscreen')
    await expect(fullscreen).toBeVisible()
    await expect.poll(async () => Math.round((await fullscreen.boundingBox())!.height)).toBe(1000)
    await shot('CX18-pivot')
    await page.getByRole('button', { name: '还原窗口', exact: true }).click()

    await move('客户级别', 'columns', 'available')
    const subject = fieldIn('available', '客户级别').getByRole('checkbox')
    await expect(subject).not.toBeChecked()
    await subject.check()
    await expect(fieldIn('rows', '客户级别')).toBeVisible()
    await subject.uncheck()
    await idle()
    await move('客户级别', 'available', 'columns', undefined, true)
    await expect(subject).toBeChecked()

    if (width === 1440) await move('行业', 'rows', 'pages')
    else {
      const handle = fieldIn('rows', '行业').locator('.field-handle')
      const start = (await handle.boundingBox())!
      const end = (await zone('pages').boundingBox())!
      const touch = await page.context().newCDPSession(page)
      await touch.send('Emulation.setTouchEmulationEnabled', { enabled: true })
      try {
        await touch.send('Input.dispatchTouchEvent', {
          type: 'touchStart',
          touchPoints: [{ x: start.x + start.width / 2, y: start.y + start.height / 2 }],
        })
        await touch.send('Input.dispatchTouchEvent', {
          type: 'touchMove',
          touchPoints: [{ x: end.x + 140, y: end.y + end.height / 2 }],
        })
        await expect(zone('pages')).toHaveClass(/drop-axis/)
        await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
      } finally {
        await touch.send('Emulation.setTouchEmulationEnabled', { enabled: false })
        await touch.detach()
      }
      await expect(fieldIn('pages', '行业')).toBeVisible()
      await idle()
    }
    await frameResult.getByLabel('行业页筛选').click()
    await page.getByRole('button', { name: 'TECH', exact: true }).click()
    await expect(frameResult.getByLabel('行业页筛选')).toContainText('TECH')
    await expect(frameResult.getByText('筛选 行业 · TECH')).toBeVisible()
    await expect(result).toContainText('1')
    await shot('CX18-page-filter')
    await move('行业', 'pages', 'rows')

    await move('客户级别', 'columns', 'pages')
    await frameResult.getByLabel('客户级别页筛选').click()
    await page.getByRole('button', { name: 'A', exact: true }).click()
    await expect(frameResult.getByLabel('客户级别页筛选')).toContainText('A')
    await expect(result).toContainText('TECH')
    await expect(result).not.toContainText('A')
    await expect(result).toContainText('1')

    await move('客户级别', 'pages', 'measures')
    await expect(result).toContainText('客户级别（计数）')
    await expect(
      result.getByRole('row').filter({ hasText: 'TECH' }).getByRole('cell').last(),
    ).toHaveText('1')
    await frameResult.getByRole('button', { name: '选择数据显示列', exact: true }).click()
    const fields = page.getByRole('dialog', { name: '选择数据显示列' })
    await fields.getByText('客户编号计数', { exact: true }).click()
    await fields.getByRole('button', { name: '确定', exact: true }).click()
    await expect(result).not.toContainText('客户编号计数')
    await frameResult.getByRole('button', { name: '选择数据显示列', exact: true }).click()
    await fields.getByText('客户编号计数', { exact: true }).click()
    await fields.getByRole('button', { name: '确定', exact: true }).click()
    await expect(result).toContainText('客户编号计数')
    await move('客户级别', 'measures', 'rows')
    const rowFields = zone('rows').locator('.field-handle')
    if (width === 1440) {
      await move('客户级别', 'rows', 'rows', '行业')
      await expect(rowFields).toHaveText(['客户级别', '行业'])
    } else {
      await fieldIn('rows', '客户级别').locator('.field-menu-trigger').click()
      await page.getByRole('button', { name: '前移', exact: true }).click()
      await expect(rowFields).toHaveText(['客户级别', '行业'])
    }
    await fieldIn('rows', '客户级别').locator('.field-handle').press('ArrowRight')
    await expect(rowFields).toHaveText(['行业', '客户级别'])
    await idle()
    await pressTool('折叠全部')
    await expect(result.getByRole('button', { name: '展开 TECH', exact: true })).toBeVisible()
    await expect(result.getByText('A', { exact: true })).toHaveCount(0)
    await pressTool('展开全部')
    await expect(result.getByText('A', { exact: true })).toBeVisible()
    await pressTool('树形行头')
    await expect(result.getByRole('columnheader', { name: '行标签' })).toBeVisible()
    await pressTool('表格式')
    if (width === 1440) {
      const resize = result.getByRole('separator', { name: '调整列宽 行业' })
      const grip = (await resize.boundingBox())!
      await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2)
      await page.mouse.down()
      await page.mouse.move(grip.x + grip.width / 2 + 28, grip.y + grip.height / 2, { steps: 6 })
      await page.mouse.up()
      await expect(resize).toHaveAttribute('aria-valuenow', '180')
    } else {
      const scroll = frameResult.locator('.pivot-scroll')
      await expect.poll(() => scroll.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
      const firstRowHeading = result.locator('tbody th').first()
      const left = await firstRowHeading.evaluate((el) => el.getBoundingClientRect().left)
      await scroll.evaluate((el) => {
        el.scrollLeft = 100
      })
      await expect
        .poll(() => firstRowHeading.evaluate((el) => el.getBoundingClientRect().left))
        .toBe(left)
      await scroll.evaluate((el) => {
        el.scrollLeft = 0
      })
    }
    await fieldIn('rows', '行业').locator('.field-menu-trigger').click()
    await page.getByRole('button', { name: '隐藏字段小计', exact: true }).click()
    await idle()
    await expect(result.getByText('小计', { exact: true })).toHaveCount(0)
    await fieldIn('rows', '行业').locator('.field-menu-trigger').click()
    await page.getByRole('button', { name: '显示字段小计', exact: true }).click()
    await expect(result.getByText('小计', { exact: true })).toBeVisible()
    await expect(result).toContainText('A')
    await result.getByRole('button', { name: '折叠 TECH', exact: true }).click()
    await expect(result).not.toContainText('A')
    await result.getByRole('button', { name: '展开 TECH', exact: true }).click()
    await expect(result).toContainText('A')

    await result.getByRole('button', { name: '客户级别 成员筛选', exact: true }).click()
    const members = page.getByLabel('客户级别成员', { exact: true })
    await members.getByRole('textbox', { name: '搜索成员' }).fill('A')
    await expect(members.getByText('A', { exact: true })).toBeVisible()
    await shot('CX18-members')
    await members.getByRole('button', { name: '反选', exact: true }).click()
    await members.getByRole('button', { name: '应用筛选', exact: true }).click()
    await expect(frameResult).toContainText('没有符合条件的数据')
    await frameResult
      .getByTestId('pivot-rows')
      .getByRole('button', { name: '客户级别 成员筛选', exact: true })
      .click()
    await members.getByRole('button', { name: '全选', exact: true }).click()
    await members.getByRole('button', { name: '应用筛选', exact: true }).click()
    await expect(result).toContainText('A')

    await frameResult.getByRole('button', { name: '旋转坐标轴', exact: true }).click()
    await expect(frameResult.getByTestId('pivot-columns')).toContainText('行业')
    await expect(result).toContainText('TECH')
    await shot('CX18-rotated')
    await fieldIn('columns', '行业').locator('.field-menu-trigger').click()
    await page.getByRole('button', { name: '降序', exact: true }).click()
    await idle()
    await fieldIn('columns', '行业').locator('.field-menu-trigger').click()
    await expect(page.getByRole('button', { name: '降序', exact: true })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await page.getByRole('button', { name: '按度量排序', exact: true }).click()
    await expect(page.getByRole('dialog', { name: '数据排序' })).toBeVisible()
    await page
      .getByRole('dialog', { name: '数据排序' })
      .getByRole('button', { name: '取消', exact: true })
      .click()
    await frameResult.getByRole('button', { name: '数据排序', exact: true }).click()
    const sort = page.getByRole('dialog', { name: '数据排序' })
    await sort.getByLabel('行或列字段').selectOption({ label: '行业' })
    await sort.getByLabel('排序依据').selectOption({ label: '客户编号计数' })
    await sort.getByLabel('顺序').selectOption({ label: '降序' })
    await shot('CX18-sort')
    await sort.getByRole('button', { name: '应用排序', exact: true }).click()
    await expect(result).toContainText('TECH')
    const refreshed = page.waitForResponse(
      (response) => response.url().endsWith('/pivot') && response.request().method() === 'POST',
    )
    await pressTool('刷新')
    expect((await refreshed).ok()).toBe(true)
    await idle()

    await pressTool('显示合计')
    await idle()
    await expect(result.getByText('总计', { exact: true })).toHaveCount(0)
    await expect(result.getByText('小计', { exact: true })).toHaveCount(0)
    await frameResult.getByRole('button', { name: '导出', exact: true }).click()
    const exportDialog = page.getByRole('dialog', { name: '导出统计数据' })
    await exportDialog.getByLabel('文件格式').selectOption('csv')
    const csvExport = page.waitForEvent('download')
    await exportDialog.getByRole('button', { name: '下载', exact: true }).click()
    const pivotCSV = await csvExport
    expect(pivotCSV.suggestedFilename()).toBe('客户分布.csv')
    expect(await readFile((await pivotCSV.path())!, 'utf8')).toContain('TECH / A / 客户编号计数')
    await frameResult.getByRole('button', { name: '导出', exact: true }).click()
    await exportDialog.getByLabel('文件格式').selectOption('xlsx')
    const xlsx = page.waitForEvent('download')
    await exportDialog.getByRole('button', { name: '下载', exact: true }).click()
    const xlsxFile = await xlsx
    expect(xlsxFile.suggestedFilename()).toBe('客户分布.xlsx')
    expect((await readFile((await xlsxFile.path())!)).subarray(0, 4)).toEqual(
      Buffer.from([0x50, 0x4b, 3, 4]),
    )
    await xlsxFile.saveAs(join(process.env.VERIFY_DIR!, `crm-pivot-${width}.xlsx`))

    await page.evaluate(() => {
      const append = document.body.append.bind(document.body)
      document.body.append = (...nodes) => {
        append(...nodes)
        for (const node of nodes) {
          if (node instanceof HTMLIFrameElement && node.title === '透视表打印预览') {
            node.contentWindow!.print = () => {
              node.dataset.printInvoked = 'true'
            }
          }
        }
      }
    })
    await frameResult.getByRole('button', { name: '打印预览', exact: true }).click()
    const printFrame = page.locator('iframe[title="透视表打印预览"]')
    await expect(printFrame).toHaveAttribute('data-print-invoked', 'true')
    await expect(printFrame.contentFrame().getByRole('table')).toContainText(
      'TECH / A / 客户编号计数',
    )
    await closeReportResult(page)
    await expect(runtime).toContainText('检索记录数 1')
    await expect(runtime).toContainText('全部空间 200.00 MB')
    await shot('CX18-history')
    await expect(runtime.getByText(/客户分布-.*\.cus$/)).toBeVisible()
    const fileLink = runtime.getByRole('link', { name: '下载', exact: true }).first()
    const fileUrl = (await fileLink.getAttribute('href'))!
    const download = page.waitForEvent('download')
    await runtime.getByRole('link', { name: '下载', exact: true }).first().click()
    const resultFile = await download
    expect(resultFile.suggestedFilename()).toMatch(/\.cus$/)
    expect((await readFile((await resultFile.path())!)).subarray(0, 6)).toEqual(
      Buffer.from([0x37, 0x7a, 0xbc, 0xaf, 0x27, 0x1c]),
    )
    await resultFile.saveAs(join(process.env.VERIFY_DIR!, `crm-${width}.cus`))
    await runtime.getByRole('button', { name: '删除', exact: true }).first().click()
    await page
      .locator('.arco-modal:visible')
      .filter({ hasText: '删除查询结果' })
      .getByRole('button', { name: '删除', exact: true })
      .click()
    await expect(runtime.locator(`a[href="${fileUrl}"]`)).toHaveCount(0)
    expect((await page.request.get(fileUrl)).status()).toBe(404)
    const csv = page.waitForEvent('download')
    await runtime.getByRole('button', { name: '快速导出', exact: true }).click()
    const csvFile = await csv
    expect(csvFile.suggestedFilename()).toBe('报表.csv')
    const csvData = await readFile((await csvFile.path())!, 'utf8')
    expect(csvData).toContain('TECH,1')
    expect(csvData).not.toContain('客户级别')

    const { account, quote } = crmRows()
    // Report date bounds use the database time zone. Create the test record at local noon.
    const fixture = e2eSQL(`
      select json_build_object(
        'day', to_char(candidate.day, 'YYYY-MM-DD'),
        'expectedOn', to_char((candidate.day + time '12:00')::timestamptz,
                              'YYYY-MM-DD"T"HH24:MI:SSTZH:TZM'),
        'team', a.team_id
      )
      from (select date '2030-02-01' + n as day from generate_series(0, 60) n) candidate
      join crm_account a on a.id=${account}
      where not exists (
        select 1 from crm_opportunity o
        where o.expected_on >= candidate.day::timestamp
          and o.expected_on < (candidate.day + 1)::timestamp
      )
      order by candidate.day limit 1
    `)
    expect(fixture, '销售漏斗用例需要一个没有其他商机的本地成交日').not.toBe('')
    const { day, expectedOn, team } = JSON.parse(fixture) as {
      day: string
      expectedOn: string
      team: number
    }
    const { csrf } = await (await page.request.get('/api/me')).json()
    const headers = { 'X-XHSKY-CSRF': csrf, Origin: new URL(page.url()).origin }
    const dateField = crmItem('crm_opportunity.expected_on')
    const wasIndexed = e2eSQL(
      `select coalesce(isindexed,'N') from sys_column where id=${dateField}`,
    )
    const opportunityPath = '/api/data/crm_opportunity'
    const created = await page.request.post(opportunityPath, {
      headers,
      data: {
        name: `CX-14 漏斗 ${width}-${Date.now()}`,
        account_id: account,
        team_id: team,
        expected_on: expectedOn,
        manual_amount: 100,
      },
    })
    expect(created.status(), await created.text()).toBe(201)
    const { id: opportunity } = (await created.json()) as { id: number }
    const funnel = reports['销售漏斗']
    const funnelPath = `/api/e/report-query/${funnel}`
    let runId: string | undefined
    try {
      e2eSQL(`update sys_column set isindexed='Y' where id=${dateField}`)
      await open(page, `ba_report_${funnel}`)
      for (const bound of ['起始', '结束']) {
        const date = runtime.getByPlaceholder('预计成交日' + bound + '日期', { exact: true })
        await date.fill(day)
        await date.press('Tab')
        await expect(date).toHaveValue(day)
      }
      // At 390 px the date panels stay open over the run button; an outside click closes them.
      await runtime.click({ position: { x: 4, y: 4 } })
      await expect(page.locator('.arco-trigger-popup .arco-picker-container:visible')).toHaveCount(
        0,
      )
      const queued = page.waitForResponse(
        (response) =>
          response.url().endsWith(funnelPath + '/jobs') && response.request().method() === 'POST',
      )
      await run.click()
      const job = await queued
      expect(job.status(), await job.text()).toBe(202)
      runId = ((await job.json()) as { run_id: string }).run_id
      expect(runId).toMatch(/^\d+$/)
      const compactDay = day.replaceAll('-', '')
      expect(job.request().postDataJSON().conditions.expected_on).toEqual({
        input: `${compactDay}~${compactDay}`,
      })
      await runtime.getByRole('button', { name: new RegExp(`-${runId}\\.cus$`) }).click()
      frameResult = page.getByTestId('report-pivot')
      await expect(frameResult.getByText(/事实数据 1 行/)).toBeVisible()
      result = frameResult.getByTestId('ba-result')
      await expect(result).toContainText('预计金额合计')
      await expect(result).toContainText('100')
      await shot('summary')
      await closeReportResult(page)
    } finally {
      try {
        if (runId) {
          const removed = await page.request.delete(`${funnelPath}/history/${runId}`, { headers })
          expect([200, 404], await removed.text()).toContain(removed.status())
        }
      } finally {
        try {
          // Table rules forbid deleting opportunities through the API; remove the fixture row directly.
          // Automatic collaborator rows reference it, so they go first.
          const id = Number(opportunity)
          e2eSQL(`delete from crm_collaborator where opportunity_id=${id};
            delete from crm_opportunity where id=${id}`)
        } finally {
          e2eSQL(`update sys_column set isindexed='${wasIndexed}' where id=${dateField}`)
        }
      }
    }

    const other = e2eSQL("select id from crm_account where name='夹具客户乙'")
    await open(page, 'crm_account')
    await expect(
      page.getByRole('button', { name: `打开记录 ${account}`, exact: true }),
    ).toBeVisible()
    const query = page.locator('.query-card')
    const toggle = query.locator('.query-toggle')
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    await query.getByRole('textbox', { name: '客户名称', exact: true }).fill('夹具客户甲')
    await page.locator('.toolbar-query-actions').getByRole('button', { name: '查找' }).click()
    await expect(page.getByRole('button', { name: `打开记录 ${other}`, exact: true })).toHaveCount(
      0,
    )
    const listTemplate =
      't' + e2eSQL("select id from re_report where name='夹具客户名单' and reporttype='L'")
    const listPrint = page
      .locator('.template-toolbar')
      .getByRole('button', { name: '打印', exact: true })
    const dialog = page.locator('.arco-modal:visible').last()
    const frame = page.frameLocator('iframe[title="JRXML 打印预览"]')
    await listPrint.click()
    await expect(dialog).toContainText('当前查询结果')
    await dialog.getByLabel('打印模板', { exact: true }).selectOption(listTemplate)
    await dialog.getByRole('button', { name: '生成预览' }).click()
    await expect(dialog).toContainText('已生成 1 条记录')
    await expect(frame.getByText('客户名单', { exact: true })).toBeVisible()
    await expect(frame.getByText('夹具客户甲', { exact: true })).toBeVisible()
    await expect(frame.getByText('夹具客户乙', { exact: true })).toHaveCount(0)
    await shot('list-print')
    await dialog.locator('.arco-modal-close-btn').click()

    await page.locator('.ag-row .ag-selection-checkbox').first().click()
    await listPrint.click()
    await expect(dialog).toContainText('选中记录：1 条')
    await dialog.getByLabel('打印模板', { exact: true }).selectOption(listTemplate)
    await dialog.getByRole('button', { name: '生成预览' }).click()
    await expect(dialog).toContainText('已生成 1 条记录')
    await expect(frame.getByText('夹具客户甲', { exact: true })).toBeVisible()
    await dialog.locator('.arco-modal-close-btn').click()

    await open(page, 'crm_quote')
    await page.getByRole('button', { name: `打开记录 ${quote}`, exact: true }).click()
    await dialog.getByRole('button', { name: '打印', exact: true }).click()
    await dialog.getByLabel('打印模板', { exact: true }).selectOption('t' + crmQuoteTemplate())
    await dialog.getByRole('button', { name: '生成预览' }).click()
    const quoteNo = e2eSQL(`select quote_no from crm_quote where id=${quote}`)
    for (const text of ['报价单', quoteNo, '含税总计', '报价明细', '数量', '行金额'])
      await expect(frame.getByText(text, { exact: true }).first()).toBeVisible()
    await shot('object-print')
  })
}
