import { publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

function sql(query: string) {
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
  // Same isolation rule as scripts/e2e.sh: only the disposable E2E database may be written.
  if (
    !/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(parsed.pathname) ||
    decodeURIComponent(parsed.username) !== 'xhsky_owner'
  )
    throw new Error('Isolated xhsky_e2e* database required')
  const result = execFileSync('psql', ['-X', '-qAt', '-v', 'ON_ERROR_STOP=1', '-c', query], {
    env: {
      ...process.env,
      PGDATABASE: parsed.pathname.slice(1),
      PGHOST: parsed.hostname,
      PGPORT: parsed.port || '5432',
      PGUSER: 'xhsky_owner',
      PGPASSWORD: decodeURIComponent(parsed.password),
    },
    encoding: 'utf8',
  }).trim()
  publishSQLConfiguration(query)
  return result
}

// R4 C3: SUMMETHOD=sum shows 页合计 for the page and 总合计 for the whole query automatically.
test('R4 统计方法 sum：页合计与总合计', async ({ page }) => {
  sql("update sys_column set summethod='sum' where sys_table_id=10010 and dbname='ORDERNO'")
  try {
    const all = Number(sql('select coalesce(sum(orderno),0) from sys_table'))
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await revealMenu(page, 'sys_table')
    await page.locator('aside [data-table="sys_table"]').last().click()
    const bar = page.getByTestId('list-subtotal')
    await expect(bar).toContainText('页合计')
    await expect(bar).toContainText('序号')
    await expect(bar.getByRole('button', { name: '计算总合计', exact: true })).toHaveCount(0)
    await expect(page.getByTestId('full-subtotal')).toContainText(
      '序号 ' + all.toLocaleString('zh-CN'),
    )
    const paged = page.waitForResponse(
      (r) => r.url().includes('subtotal=only') && r.url().includes('start=20'),
    )
    await page.getByRole('button', { name: '下页', exact: true }).click()
    await paged
    await expect(page.getByTestId('page-range')).toContainText('第 21–40 条')
    await expect(page.getByTestId('full-subtotal')).toContainText(
      '序号 ' + all.toLocaleString('zh-CN'),
    )
    // Refresh also automatically reloads the total.
    await page.getByRole('button', { name: '刷新', exact: true }).first().click()
    await expect(page.getByTestId('full-subtotal')).toContainText(
      '序号 ' + all.toLocaleString('zh-CN'),
    )
  } finally {
    sql("update sys_column set summethod=null where sys_table_id=10010 and dbname='ORDERNO'")
  }
})

// R4 T3: an ISBIG table shows a notice and no rows until a condition is entered.
test('R4 海量表：无查询条件时不查询并提示', async ({ page }) => {
  sql("update sys_table set isbig='Y' where name='SYS_TABLE'")
  try {
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await revealMenu(page, 'sys_table')
    await page.locator('aside [data-table="sys_table"]').last().click()
    await expect(page.getByTestId('list-notice')).toContainText('请先输入查询条件')
    await expect(page.locator('.list-grid .ag-row')).toHaveCount(0)
    const query = page.locator('.query-card')
    const toggle = query.locator('.query-toggle')
    await expect(toggle).toBeVisible()
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
    const name = query.getByRole('textbox', { name: '名称', exact: true })
    await name.fill('SYS_TABLE')
    await name.press('Enter')
    await expect(page.getByTestId('list-notice')).toHaveCount(0)
    await expect(page.getByRole('button', { name: '打开记录 10010', exact: true })).toBeVisible()
  } finally {
    sql("update sys_table set isbig='N' where name='SYS_TABLE'")
  }
})

// R4 T11: 短信报表 uses the published form binding and both SMS switches.
test('R4 短信报表：表与用户开启短信后生成任务', async ({ page }) => {
  const host = Number(sql("select id from sys_table where name='SYS_DW_TOOLS'"))
  expect(host).toBeGreaterThan(0)
  const previous = sql(`
    select jsonb_build_object('form_sms',t.issms,'user_sms',u.issms,'phone',u.phone2,
      'binding',(select to_jsonb(b) from sys_sms_report_binding b where b.sys_table_id=t.id))
    from sys_table t,xhsky_user u where t.id=${host} and u.id=1
  `).replaceAll("'", "''")
  const recordno = 'R4E2E-' + Date.now()
  try {
    sql(`
      insert into sys_sms_report_binding
        (sys_table_id,report_or_view_ref,sys_process_id,queue_id,recipient_policy,isactive)
      values (${host},${host},
        (select id from sys_process where handler_key='sms.report' and handler_version='1'
          and isactive='Y' and coalesce(sys_client_id,0)=0 and coalesce(sys_org_id,0)=0),
        (select id from sys_processqueue where name='SMS_REPORT'
          and isactive='Y' and coalesce(sys_client_id,0)=0 and coalesce(sys_org_id,0)=0),
        'requester','Y')
      on conflict (sys_table_id) do update set
        report_or_view_ref=excluded.report_or_view_ref,sys_process_id=excluded.sys_process_id,
        queue_id=excluded.queue_id,recipient_policy='requester',template_ref=null,isactive='Y';
      update sys_table set issms='Y' where id=${host};
      update xhsky_user set issms='Y', phone2='13800000000' where id=1
    `)
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await revealMenu(page, 'sys_dw_tools')
    await page.locator('aside [data-table="sys_dw_tools"]').last().click()
    await page.getByRole('button', { name: '短信报表', exact: true }).click()
    const dialog = page.locator('.arco-modal:visible').last()
    await expect(dialog.getByRole('textbox', { name: '报表名称', exact: true })).toHaveValue(
      '下载工具$D',
    )
    await dialog.getByRole('textbox', { name: '记录号', exact: true }).fill(recordno)
    await dialog.getByRole('button', { name: '生成任务', exact: true }).click()
    await expect(page.getByText('任务已生成')).toBeVisible()
    expect(
      Number(
        sql(
          `select count(*) from xhsky_c_job_run r join sys_processqueue q on q.id=r.queue_id
           where q.name='SMS_REPORT' and r.handler_key='sms.report' and r.params->>'recordno'='${recordno}'`,
        ),
      ),
    ).toBe(1)
  } finally {
    sql(`
      delete from sys_sms_report_binding where sys_table_id=${host}
        and ('${previous}'::jsonb->'binding')='null'::jsonb;
      update sys_sms_report_binding b set
        report_or_view_ref=s.report_or_view_ref,sys_process_id=s.sys_process_id,queue_id=s.queue_id,
        recipient_policy=s.recipient_policy,template_ref=s.template_ref,isactive=s.isactive
      from jsonb_populate_record(null::sys_sms_report_binding,
        nullif('${previous}'::jsonb->'binding','null'::jsonb)) s
      where b.sys_table_id=s.sys_table_id;
      update sys_table set issms='${previous}'::jsonb->>'form_sms' where id=${host};
      update xhsky_user set issms='${previous}'::jsonb->>'user_sms',
        phone2='${previous}'::jsonb->>'phone' where id=1
    `)
  }
})
