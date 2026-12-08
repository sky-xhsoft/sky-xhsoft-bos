import { e2eSQL as sql, publishMetadata, publishConfigurationChange } from './meta-publish'
import { mkdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
import { closeReportResult, openReportResult, reportWorker } from './report-results'

reportWorker()
async function api(page: Page, path: string, method = 'GET', body?: unknown) {
  const result = await page.evaluate(
    async ({ path, method, body }) => {
      const me = await fetch('/api/me').then((r) => r.json())
      const r = await fetch('/api' + path, {
        method,
        headers: { 'Content-Type': 'application/json', 'X-XHSKY-CSRF': me.csrf },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
      const data = await r.json()
      if (!r.ok) throw new Error(`${path}: ${r.status} ${JSON.stringify(data)}`)
      return data
    },
    { path, method, body },
  )
  await publishConfigurationChange(page, path, method)
  return result
}
async function openMenu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
for (const width of [1440, 390]) {
  test(`BA 配置到运行、汇总导出、多维查询和动作 ${width}`, async ({ page }) => {
    test.setTimeout(150000)
    const warnings: string[] = []
    page.on('console', (m) => {
      if (m.type() === 'warning' && m.text().includes('[Vue warn]')) warnings.push(m.text())
    })
    const stamp = String(Date.now()),
      templates: number[] = [],
      categories: number[] = [],
      queries: number[] = []
    const grants = sql(
      "select coalesce(jsonb_agg(to_jsonb(p)),'[]') from b_groupperm p where group_id=1 and sys_directory_id in (170910,170911,170912)",
    )
    sql(
      `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,170910,19,'{"kind":"true"}'),(1,170911,19,'{"kind":"true"}'),(1,170912,19,'{"kind":"true"}') on conflict(group_id,sys_directory_id) do update set permission=19`,
    )
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    try {
      const category = await api(page, '/data/re_v_cxtab_category', 'POST', {
        name: 'BA运行' + stamp,
      })
      categories.push(Number(category.id))
      for (let i = 1; i <= 3; i++) {
        const fact = await api(page, '/data/re_v_cxtab_category', 'POST', {
          name: `BA事实${stamp}-${i}`,
          description: i < 3 ? '东区' : '西区',
          orderno: i,
        })
        categories.push(Number(fact.id))
      }
      const queues = await api(page, '/data/sys_processqueue')
      const template = await api(page, '/data/re_v_cxtab', 'POST', {
        name: 'BA受控报表' + stamp,
        re_cxtab_category_id: category.id,
        sys_table_id: 170000,
        sys_processqueue_id: queues.rows[0].id,
      })
      templates.push(Number(template.id))
      const path = `/e/config/templates/${template.id}`
      let v = await api(page, path + '/definition')
      const amount = v.fields.find((f: { key: string }) => f.key === 'orderno').id
      const dimension = (key: string, label: string, position: string) => ({
        columnlink: 'RE_V_CXTAB_CATEGORY.' + key,
        description: label,
        position_: position,
        orderno: 0,
        hidehtml: 'N',
        measure_order: '',
        isactive: 'Y',
      })
      await api(page, path + '/definition', 'PUT', {
        revision: v.revision,
        row_totals: true,
        column_totals: true,
        filters: [
          { field: 'RE_V_CXTAB_CATEGORY.NAME', op: 'contains', values: ['BA事实' + stamp] },
        ],
        dimensions: [dimension('DESCRIPTION', '区域', 'V'), dimension('NAME', '条目', 'H')],
        facts: [
          {
            sys_column_id: amount,
            description: '金额合计',
            function_: 'SUM',
            valuename: 'TOTAL',
            userfact: '',
            valueformat: '#0.00',
            sgrade: 0,
            orderno: 0,
            isactive: 'Y',
          },
        ],
      })
      await api(
        page,
        `/data/re_cxtab_jpara?parent_table=re_v_cxtab&parent_id=${template.id}`,
        'POST',
        {
          name: 'REGION',
          description: '中文描述',
          sys_column_id: v.fields.find((f: { key: string }) => f.key === 'description').id,
          paratype: 'S',
          selectiontype: 'S',
          nullable: 'Y',
        },
      )
      await page.reload()
      await page.getByRole('button', { name: '报表分析', exact: true }).click()
      await openMenu(page, 'ba_report_' + template.id)
      const runtime = page.getByTestId('ba-runtime')
      await runtime.getByRole('button', { name: '多维数据表', exact: true }).click()
      let frame = await openReportResult(page)
      await expect(frame.getByText(/事实数据 3 行/)).toBeVisible()
      await expect(frame.getByTestId('ba-result')).toContainText('6.00')
      await expect(frame.getByTestId('ba-result')).toContainText('合计')
      mkdirSync(process.env.VERIFY_DIR!, { recursive: true })
      await page.screenshot({ path: join(process.env.VERIFY_DIR!, `BA-runtime-${width}.png`) })
      await closeReportResult(page)
      const favorite = 'ba_report_' + template.id
      await api(page, '/favorites', 'POST', { table: favorite })
      expect(await api(page, '/favorites')).toContainEqual(
        expect.objectContaining({ table: favorite }),
      )
      expect(await api(page, '/favorites/manage?kind=menu')).toContainEqual(
        expect.objectContaining({ table: favorite, is_report: true }),
      )
      const runRevision = (await api(page, path + '/definition')).revision
      const catalogGrants = sql(
        "select coalesce(jsonb_agg(to_jsonb(p)),'[]') from b_groupperm p where group_id=1 and sys_directory_id=140007",
      )
      try {
        sql(`insert into b_groupperm(group_id,sys_directory_id,permission) values(1,140007,0)
          on conflict(group_id,sys_directory_id) do update set permission=0`)
        expect(await api(page, '/menu')).not.toContainEqual(
          expect.objectContaining({ table: favorite }),
        )
        expect(await api(page, '/favorites')).not.toContainEqual(
          expect.objectContaining({ table: favorite }),
        )
        // Catalog visibility and template/source execution permissions are independent.
        expect(
          (await api(page, path + '/run', 'POST', { revision: runRevision })).source_rows,
        ).toBe(3)
      } finally {
        sql('delete from b_groupperm where group_id=1 and sys_directory_id=140007')
        sql(
          `insert into b_groupperm select * from jsonb_populate_recordset(null::b_groupperm,'${catalogGrants.replaceAll("'", "''")}'::jsonb)`,
        )
        await api(page, '/favorites/' + favorite, 'DELETE')
      }
      expect(await api(page, '/menu')).toContainEqual(expect.objectContaining({ table: favorite }))
      try {
        sql('update b_groupperm set permission=0 where group_id=1 and sys_directory_id=170910')
        await expect(api(page, path + '/run', 'POST', { revision: runRevision })).rejects.toThrow(
          ': 403',
        )
      } finally {
        sql('update b_groupperm set permission=19 where group_id=1 and sys_directory_id=170910')
      }
      const downloadPromise = page.waitForEvent('download')
      await runtime.getByRole('button', { name: '快速导出', exact: true }).click()
      const download = await downloadPromise
      const file = await download.path()
      const csv = readFileSync(file!, 'utf8')
      expect(csv).toContain('金额合计')
      expect(csv).not.toContain('条目')
      expect(csv).not.toContain('合计,')
      await runtime.getByRole('textbox', { name: '中文描述', exact: true }).fill('东区')
      await runtime.getByRole('button', { name: '多维数据表', exact: true }).click()
      await expect(runtime.getByRole('button', { name: /\.cus$/ })).toHaveCount(2)
      frame = await openReportResult(page)
      await expect(frame.getByText(/事实数据 2 行/)).toBeVisible()
      await closeReportResult(page)
      const query = await api(page, '/data/re_query', 'POST', {
        name: 'BA多维' + stamp,
        re_cxtab_id: template.id,
        is_share: 'N',
      })
      queries.push(Number(query.id))
      await page.getByRole('button', { name: '系统管理', exact: true }).click()
      await openMenu(page, 're_query')
      await page.getByRole('button', { name: `打开记录 ${query.id}`, exact: true }).click()
      let object = page.locator('.object-modal')
      await object.getByRole('button', { name: '定义维度和度量', exact: true }).click()
      const editor = page.locator('.ba-definition-dialog')
      await expect(editor).toContainText('行小计/总计')
      await editor.getByRole('button', { name: '保存交叉表定义', exact: true }).click()
      await expect(editor).toHaveCount(0)
      await publishMetadata(page)
      await object.getByRole('button', { name: '运行报表', exact: true }).click()
      await page
        .getByTestId('ba-runtime')
        .getByRole('button', { name: '运行查询', exact: true })
        .click()
      await expect(page.getByTestId('ba-runtime')).toContainText('事实数据 3 行')
      await page.reload()
      await page.getByRole('button', { name: '系统管理', exact: true }).click()
      await openMenu(page, 're_v_cxtab')
      await page.getByRole('button', { name: `打开记录 ${template.id}`, exact: true }).click()
      object = page.locator('.object-modal')
      for (const label of ['参数定义', '关联表', '报表模板下载', '报表模板语句'])
        await expect(object.getByRole('tab', { name: new RegExp(`^${label} \\(`) })).toBeVisible()
      await object.getByRole('button', { name: '报表操作', exact: true }).click()
      await page.getByText('私有另存为', { exact: true }).click()
      const action = page
        .locator('.arco-modal')
        .filter({ has: page.getByLabel('新模板名称', { exact: true }) })
      await action.getByLabel('新模板名称', { exact: true }).fill('BA副本' + stamp)
      await action.getByRole('button', { name: '私有另存为', exact: true }).click()
      await expect(action.locator('pre')).toContainText('"private": true')
      const copied = JSON.parse(await action.locator('pre').innerText())
      templates.push(Number(copied.id))
      await action.getByRole('button', { name: '关闭', exact: true }).click()
      await object.getByRole('button', { name: '生成报表语句', exact: true }).click()
      const generate = page
        .locator('.arco-modal:visible')
        .filter({ has: page.getByRole('button', { name: '生成报表语句', exact: true }) })
        .last()
      const generateButton = generate.getByRole('button', { name: '生成报表语句', exact: true })
      await expect(generateButton).not.toHaveClass(/arco-btn-loading/)
      await generateButton.click()
      await expect(generate.locator('pre')).toContainText('sha256')
      await generate.getByRole('button', { name: '关闭', exact: true }).click()
      await object.locator('.arco-modal-close-btn').first().click()
      await publishMetadata(page)
      await page.getByRole('button', { name: '报表分析', exact: true }).click()
      await openMenu(page, 'ba_report_' + template.id)
      const chooser = runtime.getByRole('combobox', { name: '当前模板' })
      await expect(chooser.locator('option')).toHaveCount(2)
      await chooser.selectOption(String(copied.id))
      await expect(runtime.getByText('暂无历史查询结果')).toBeVisible()
      await chooser.selectOption(String(template.id))
      await expect(runtime.getByRole('button', { name: /\.cus$/ })).toHaveCount(2)
      v = await api(page, path + '/definition')
      sql(`update re_v_cxtab set pre_procedure='LEGACY_UNMIGRATED' where id=${Number(template.id)}`)
      v = await api(page, path + '/definition')
      expect(v.runtime_status).toBe('unmigrated')
      await page.reload()
      await page.getByRole('button', { name: '报表分析', exact: true }).click()
      await openMenu(page, 'ba_report_' + template.id)
      await expect(page.getByTestId('ba-runtime')).toContainText('未迁移：预计算程序')
      await expect(page.getByRole('button', { name: '多维数据表', exact: true })).toBeDisabled()
      expect(warnings).toEqual([])
    } finally {
      const safe = (ids: number[]) => (ids.every(Number.isSafeInteger) ? ids.join(',') : '-1')
      if (queries.length) sql(`delete from re_query where id in (${safe(queries)})`)
      if (templates.length) {
        for (const table of [
          're_cxtab_dimension',
          're_cxtab_fact',
          're_cxtab_jpara',
          're_cxtab_reftable',
          're_cxtab_sql',
          're_cxtab_dexp',
        ])
          sql(`delete from ${table} where re_cxtab_id in (${safe(templates)})`)
        for (const id of templates.reverse()) sql(`delete from re_v_cxtab where id=${id}`)
      }
      if (categories.length)
        sql(`delete from re_v_cxtab_category where id in (${safe(categories)})`)
      sql('delete from b_groupperm where group_id=1 and sys_directory_id in (170910,170911,170912)')
      sql(
        `insert into b_groupperm select * from jsonb_populate_recordset(null::b_groupperm,'${grants.replaceAll("'", "''")}'::jsonb)`,
      )
    }
  })
}
