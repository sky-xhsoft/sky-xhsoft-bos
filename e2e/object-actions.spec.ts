import { publishSQLConfiguration, publishConfigurationChange } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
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

async function call(page: Page, method: string, path: string, body?: unknown) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.status() === 204 ? undefined : response.json()
}

// R1: SYS_ACTION buttons configured by ACTIONTYPE (ObjButtonAction / WebActionImpl).
test('R1 配置的对象按钮：url 打开链接、adproc 打开任务实例、sp 调用存储过程、js 按原系统脚本执行', async ({
  page,
}) => {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  sql(`create or replace function public.r1_e2e_sp(p_user bigint, p_query jsonb)
 returns table(code int, message text) language sql as $f$
 select 0, '存储过程已处理 '||(p_query->>'table')||' #'||(p_query->>'id') $f$`)
  const stamp = Date.now()
  const created: number[] = []
  const action = async (label: string, actiontype: string, scripts: string, urltarget = '') => {
    const row = await call(page, 'POST', '/data/sys_action', {
      name: `R1_${actiontype}_${stamp}`,
      description: label,
      displaytype: 'objbutton',
      actiontype,
      scripts,
      urltarget,
      priority: 900 + created.length,
      sys_table_id: 14443,
      saveobj: 'none',
    })
    created.push(row.id)
  }
  try {
    await action('R1链接', 'url', 'https://example.com/r1?id=$OBJECTID$&t=$MAINTABLE$', '_blank')
    await action('R1任务', 'adproc', '本地演示程序')
    await action('R1过程', 'sp', 'r1_e2e_sp')
    await action('R1脚本', 'js', 'alert(1)')
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await revealMenu(page, 'sys_subsystem')
    await page.locator('aside [data-table="sys_subsystem"]').last().click()
    await page.getByRole('button', { name: '打开记录 1', exact: true }).click()
    const record = page.locator('.record-modal')
    await expect(record).toBeVisible()
    // url: a new window with $OBJECTID$ / $MAINTABLE$ replaced (the page is not loaded).
    await page
      .context()
      .route('https://example.com/**', (route) =>
        route.fulfill({ body: 'ok', contentType: 'text/plain' }),
      )
    const popup = page.waitForEvent('popup')
    await record.getByRole('button', { name: 'R1链接', exact: true }).click()
    expect((await popup).url()).toBe('https://example.com/r1?id=1&t=SYS_SUBSYSTEM')
    // adproc: the process's 创建任务实例 dialog.
    await record.getByRole('button', { name: 'R1任务', exact: true }).click()
    const instance = page.locator('.c-instance-modal')
    await expect(instance).toBeVisible()
    await expect(instance).toContainText('创建任务实例')
    await instance.getByRole('button', { name: '取消', exact: true }).click()
    await expect(instance).toBeHidden()
    // sp: (user id, query JSON) → (code, message).
    await record.getByRole('button', { name: 'R1过程', exact: true }).click()
    await expect(page.getByText('存储过程已处理 SYS_SUBSYSTEM #1')).toBeVisible()
    // js: the script runs as parsed page steps (alert → message), never evaluated.
    await record.getByRole('button', { name: 'R1脚本', exact: true }).click()
    const alertBox = page.locator('.arco-modal-simple:visible').filter({ hasText: 'R1脚本' })
    await expect(alertBox).toContainText('1')
    await alertBox.getByRole('button', { name: '确定', exact: true }).click()
  } finally {
    for (const id of created) await call(page, 'DELETE', `/data/sys_action/${id}`)
    sql('drop function if exists public.r1_e2e_sp(bigint, jsonb)')
  }
})
