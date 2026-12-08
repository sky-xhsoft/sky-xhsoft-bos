import { publishConfigurationChange, publishSQLConfiguration } from './meta-publish'
import { revealMenu, openTables } from './menu'
import {
  test,
  expect,
  request as requests,
  type APIRequestContext,
  type Page,
} from '../web/node_modules/@playwright/test/index.mjs'
import { spawn, spawnSync, type ChildProcess } from 'node:child_process'
import { once } from 'node:events'
import { fileURLToPath } from 'node:url'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-c'
const password = process.env.XHSKY_ADMIN_PASSWORD!
const apiURL = `http://127.0.0.1:${process.env.API_PORT ?? 8090}`
let root: APIRequestContext
let csrf = ''
let worker: ChildProcess | undefined
let triggerID = 0
let queueID = 0
let instanceID = 0
const instanceOrder = Date.now()
const fixtureSuffix = crypto.randomUUID().slice(0, 6)
const triggerName = 'C-E2E-trigger-' + fixtureSuffix
const queueName = 'C-E2E-queue-' + fixtureSuffix
const defaults = {
  WARN_ON_SUBMIT: 'Y',
  ISTREE: 'N',
  ALERT_SOUND: 'sound1',
  SEARCH_SHOW: 'N',
  FAV_SHOW: 'Y',
  REFRESH_PORTAL_GRID: 'Y',
  MESSAGES_RELOADTIME: '1',
  REFTIME: '300',
  LOCAL_CASHIER_SIGN: 'Y',
}
function fixture(sql: string) {
  const dsn = process.env.E2E_DATABASE_URL!
  const url = new URL(dsn)
  if (
    !/^xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(url.pathname.slice(1)) ||
    url.username !== 'xhsky_owner'
  )
    throw new Error('C fixture database guard')
  const result = spawnSync('psql', [dsn, '-X', '-qAt', '-v', 'ON_ERROR_STOP=1'], {
    input: sql,
    encoding: 'utf8',
  })
  if (result.status !== 0) throw new Error('C fixture SQL failed: ' + result.stderr)
  publishSQLConfiguration(sql)
  return result.stdout.trim()
}
async function write(path: string, data: unknown, method = 'POST') {
  const response = await root.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': csrf, 'Idempotency-Key': crypto.randomUUID() },
  })
  if (response.ok()) await publishConfigurationChange(root, path, method)
  return response
}
const cleanup = () => `
BEGIN;
CREATE TEMP TABLE c_e2e_messages ON COMMIT DROP AS SELECT id FROM sys_message WHERE subject='C-E2E 本地短信' AND sys_client_id=1;
CREATE TEMP TABLE c_e2e_instances ON COMMIT DROP AS SELECT instance_id AS id FROM xhsky_c_job_run WHERE params->>'message_id' IN(SELECT id::text FROM c_e2e_messages);
DELETE FROM sys_pinstance_log WHERE sys_pinstance_id IN(SELECT id FROM c_e2e_instances);
DELETE FROM xhsky_c_job_log WHERE run_id IN(SELECT id FROM xhsky_c_job_run WHERE instance_id IN(SELECT id FROM c_e2e_instances));
DELETE FROM xhsky_c_job_attempt WHERE run_id IN(SELECT id FROM xhsky_c_job_run WHERE instance_id IN(SELECT id FROM c_e2e_instances));
DELETE FROM xhsky_c_job_run WHERE instance_id IN(SELECT id FROM c_e2e_instances);
DELETE FROM sys_pinstance_para WHERE sys_pinstance_id IN(SELECT id FROM c_e2e_instances);
DELETE FROM sys_pinstance WHERE id IN(SELECT id FROM c_e2e_instances);
DELETE FROM xhsky_c_request WHERE response->>'message_id' IN(SELECT id::text FROM c_e2e_messages);
DELETE FROM sys_message_addr WHERE sys_message_id IN(SELECT id FROM c_e2e_messages);
DELETE FROM sys_message WHERE id IN(SELECT id FROM c_e2e_messages) AND source_message_id IS NOT NULL;
DELETE FROM sys_message WHERE id IN(SELECT id FROM c_e2e_messages);
DELETE FROM sys_notice2 WHERE title='C-E2E 本地短信' AND sys_client_id=1;
DELETE FROM sys_pinstance_log WHERE sys_pinstance_id IN(SELECT id FROM sys_pinstance WHERE sys_processqueue_id=${queueID});
DELETE FROM xhsky_c_job_log WHERE run_id IN(SELECT id FROM xhsky_c_job_run WHERE queue_id=${queueID});
DELETE FROM xhsky_c_job_attempt WHERE run_id IN(SELECT id FROM xhsky_c_job_run WHERE queue_id=${queueID});
DELETE FROM xhsky_c_job_run WHERE queue_id=${queueID};
DELETE FROM xhsky_c_job_cycle WHERE queue_id=${queueID};
DELETE FROM sys_pinstance_para WHERE sys_pinstance_id IN(SELECT id FROM sys_pinstance WHERE sys_processqueue_id=${queueID});
DELETE FROM sys_pinstance WHERE sys_processqueue_id=${queueID};
DELETE FROM sys_processqueue WHERE id=${queueID};
DELETE FROM sys_trigger WHERE id=${triggerID};
DELETE FROM sys_trigger WHERE name LIKE 'C-E2E-%' AND sys_client_id=1 AND id NOT IN(SELECT sys_trigger_id FROM sys_processqueue);
UPDATE sys_param SET value='消息',effective_value='消息',version=version+1,applied_version=version+1 WHERE id=120260 AND value<>'消息';
DELETE FROM xhsky_c_request WHERE action='create-instance' AND jsonb_typeof(response)='number' AND response::text NOT IN(SELECT id::text FROM sys_pinstance);
COMMIT;
`
test.beforeAll(async () => {
  root = await requests.newContext({ baseURL: apiURL })
  const login = await root.post('/api/login', { data: { username: 'admin', password } })
  expect(login.status()).toBe(200)
  csrf = (await login.json()).csrf
  triggerID = Number(
    fixture(`
    INSERT INTO sys_trigger(name,cron,description,timezone,isactive,sys_client_id,sys_org_id)
    VALUES('${triggerName}','59 59 09 * * ?','本地验收数据','UTC','Y',1,1) RETURNING id;`),
  )
  queueID = Number(
    fixture(`
    INSERT INTO sys_processqueue(name,proctype,sys_trigger_id,max_procs,description,isactive,sys_client_id,sys_org_id)
    VALUES('${queueName}','O',${triggerID},-1,'本地验收数据','Y',1,1) RETURNING id;`),
  )
  instanceID = Number(
    fixture(`
    INSERT INTO sys_pinstance(sys_client_id,sys_org_id,orderno,sys_processqueue_id,sys_process_id,sys_user_id,state,result,errormsg,record_no,ownerid,modifierid,creationdate,modifieddate,isactive)
    VALUES(1,1,${instanceOrder},${queueID},120252,1,'M',1,'本地受控失败：状态与结果独立','C-VERIFY',1,1,now(),now(),'Y') RETURNING id;`),
  )
  fixture(`INSERT INTO sys_pinstance_log(sys_client_id,sys_org_id,sys_pinstance_id,p_date,p_msg,isactive)
    VALUES(1,1,${instanceID},'2026-11-07','本地验收失败日志','Y');`)
  // Put twelve newer rows ahead of the visual fixture: it must be found by its query.
  fixture(`INSERT INTO sys_pinstance(sys_client_id,sys_org_id,orderno,sys_processqueue_id,sys_process_id,sys_user_id,state,result,record_no,isactive)
    SELECT 1,1,${instanceOrder}+n,${queueID},120252,1,'M',0,'C-E2E-noise-'||n,'Y'
    FROM generate_series(1,12) AS n;`)
  const firstPage = await (
    await root.get('/api/data/sys_pinstance?sort=id&direction=desc&page_size=10')
  ).json()
  expect(firstPage.rows).toHaveLength(10)
  expect(firstPage.rows.map((row: { id: number }) => Number(row.id))).not.toContain(instanceID)
  expect([triggerID, queueID, instanceID].every((id) => Number.isSafeInteger(id) && id > 0)).toBe(
    true,
  )
  worker = spawn(
    process.env.XHSKY_BIN ?? fileURLToPath(new URL('../bin/xh-sky-e2e', import.meta.url)),
    ['worker'],
    {
      cwd: fileURLToPath(new URL('../server', import.meta.url)),
      env: { ...process.env, DATABASE_URL: process.env.E2E_DATABASE_URL, XHSKY_WORKERS: '2' },
      stdio: 'ignore',
    },
  )
  await new Promise<void>((resolve, reject) => {
    worker!.once('spawn', resolve)
    worker!.once('error', reject)
  })
})
test.afterEach(async () => {
  const current = await (await root.get('/api/c/me/options')).json()
  const result = await write(
    '/c/me/options',
    { version: current.version, values: defaults },
    'PATCH',
  )
  expect(result.status()).toBe(200)
})
test.afterAll(async () => {
  if (worker && worker.exitCode === null && worker.signalCode === null) {
    worker.kill('SIGTERM')
    await once(worker, 'exit')
  }
  fixture(cleanup())
  await root?.dispose()
})
async function login(page: Page, username = 'admin', secret = password) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill(username)
  await page.getByRole('textbox', { name: '密码', exact: true }).fill(secret)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await openTables(page)
  await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
}
// SYS_ACTION list buttons follow 收藏夹 (user, 2026-11-14), e.g. 短信发送状态 1121 立刻发送.
async function readonlyToolbar(page: Page, actions: string[] = []) {
  await expect(page.locator('.toolbar-query-actions button')).toHaveText([
    '查找',
    '配置',
    '☆ 收藏夹',
    ...actions,
  ])
  await expect(page.locator('.toolbar-record-actions button')).toHaveText(['刷新', '更多'])
  await page.getByRole('button', { name: '更多操作', exact: true }).hover()
  const model = await (await page.request.get('/api/meta/sys_message')).json()
  expect(model.configured_mask).not.toMatch(/[AM]/)
  for (const label of ['导入', '复制', '修改选中行', '修改结果集（批量修改）']) {
    await expect(
      page.locator('.arco-dropdown-option:visible').filter({ hasText: label }),
    ).toHaveCount(0)
  }
  await page.getByRole('heading', { name: '短信发送状态', exact: true }).hover()
  await expect(page.locator('.arco-dropdown-option:visible')).toHaveCount(0)
}
async function menu(page: Page, label: string) {
  if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
    await page.getByRole('button', { name: '展开菜单', exact: true }).click()
  await revealMenu(page, label === '系统参数' ? 'sys_v_param' : label)
  await page
    .locator('aside.sidebar')
    .getByRole('menuitem', { name: new RegExp('^(?:▤\\s*)?' + label + '$') })
    .last()
    .click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
async function filterName(page: Page, name: string) {
  await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
  await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
    /arco-btn-loading/,
  )
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await expect(page.getByTestId('current-filter')).toContainText(name)
  await expect(page.locator('.selection-note')).toHaveText('共 1 条')
}
async function filterInstance(page: Page) {
  await page.getByRole('textbox', { name: '序号', exact: true }).fill(String(instanceOrder))
  await expect(page.getByRole('button', { name: '查找', exact: true })).not.toHaveClass(
    /arco-btn-loading/,
  )
  await page.getByRole('button', { name: '查找', exact: true }).click()
  await expect(page.getByTestId('current-filter')).toContainText(String(instanceOrder))
  await expect(page.locator('.selection-note')).toHaveText('共 1 条')
  await expect(
    page.getByRole('button', { name: `打开记录 ${instanceID}`, exact: true }),
  ).toBeVisible()
}
async function capture(page: Page, name: string, width: number) {
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.screenshot({
    path: `${verify}/C-${name}-${width}.png`,
    fullPage: !(await page.locator('.arco-modal:visible').count()),
    animations: 'disabled',
  })
}
async function captureModalAtSizes(page: Page, name: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    const modal = page.locator('.arco-modal:visible').last()
    await expect(modal).toBeVisible()
    const box = (await modal.boundingBox())!
    if (width === 390) {
      // W: mobile dialogs are full screen. Assert exact bounds, not a looser maximum.
      expect(box).toEqual({ x: 0, y: 0, width: 390, height: 1000 })
    } else expect(box.width).toBeLessThanOrEqual(width - 24)
    await capture(page, name, width)
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}
function objectInput(page: Page, label: string) {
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
for (const width of [1440, 390])
  test(`C 维护、状态结果、日志与设置视觉 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await login(page)
    const errors: string[] = []
    const retired = ['c_begiinning', 'c_begiinningitem', 'c_begiinning_storyitem']
    for (const table of retired) {
      expect((await root.get('/api/meta/' + table)).status()).toBe(404)
      expect((await root.get('/api/data/' + table)).status()).toBe(404)
    }
    expect((await write('/c/beginning/1/submit', { version: 1 })).status()).toBe(404)
    await expect(page.locator('aside.sidebar').getByText('期初设置', { exact: true })).toHaveCount(
      0,
    )
    page.on('pageerror', (e) => errors.push(e.message))
    for (const [label, fields, shot] of [
      ['定时器', ['名称', '定时表达式', '可用'], 'triggers'],
      ['任务队列', ['名称', '任务类型', '定时器', '最大任务数', '可用'], 'queues'],
      ['任务程序', ['名称', '可用'], 'programs'],
      ['系统参数', ['名称', '描述', '值类型', '当前值'], 'parameters-view'],
      ['发送短信', ['编号', '通知类型', '标题', '可用'], 'notices'],
      ['任务', ['序号', '任务队列', '任务程序', '可用'], 'instances'],
      ['短信发送状态', ['类型', '主题', '发送状态', '错误信息', '监控器', '可用'], 'messages'],
      ['用户设置选项', ['行号', '参数名', '描述', '参数类型', '参数长度', '可用'], 'options'],
    ] as const) {
      await menu(page, label)
      await expect(page.locator('.query-fields .query-field > span')).toHaveText([...fields])
      if (label === '短信发送状态') {
        await readonlyToolbar(page, ['立刻发送'])
        // SYS_ACTION 1121 u_message_copysend (listbutton), ported from the original.
        await expect(
          page.locator('.b-action-bar').getByRole('button', { name: '立刻发送', exact: true }),
        ).toBeVisible()
      } else await expect(page.getByRole('switch', { name: '编辑模式', exact: true })).toBeEnabled()
      if (label === '任务') {
        await filterInstance(page)
        await page.locator('.ag-body-horizontal-scroll-viewport').evaluate(
          (el, offset) => {
            el.scrollLeft = offset
          },
          width === 390 ? 495 : 0,
        )
        await expect(page.locator(`.ag-row[row-id="${instanceID}"] [col-id="state"]`)).toHaveText(
          '完成',
        )
        await expect(page.locator(`.ag-row[row-id="${instanceID}"] [col-id="result"]`)).toHaveText(
          '1',
        )
      }
      await expect(page.locator('.error-alert')).toHaveCount(0)
      await capture(page, shot, width)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
        true,
      )
    }
    if (await page.getByRole('button', { name: '展开菜单', exact: true }).isVisible())
      await page.getByRole('button', { name: '展开菜单', exact: true }).click()
    await revealMenu(page, 'sys_param')
    await page
      .locator('aside.sidebar')
      .getByRole('menuitem')
      .filter({ hasText: /^▤?系统参数$/ })
      .first()
      .click()
    await expect(page.getByRole('heading', { name: '系统参数', exact: true })).toBeVisible()
    await expect(page.locator('.error-alert')).toHaveCount(0)
    await capture(page, 'parameters-maintenance', width)
    await menu(page, '任务')
    await filterInstance(page)
    await page.getByRole('button', { name: `打开记录 ${instanceID}`, exact: true }).click()
    await page.locator('.object-modal .arco-tabs-tab').filter({ hasText: '任务日志' }).click()
    await expect(page.locator('.child-card .ag-cell[col-id="p_msg"]').first()).toHaveText(
      '本地验收失败日志',
    )
    await page.locator('.object-modal .arco-modal-body').evaluate((el) => {
      el.scrollTop = (el.querySelector('.child-card') as HTMLElement).offsetTop - 80
    })
    if (width === 390)
      await page.locator('.child-card .ag-body-horizontal-scroll-viewport').evaluate((el) => {
        el.scrollLeft = 330
      })
    await capture(page, 'instance-logs', width)
    await page.locator('.object-modal').getByRole('button', { name: 'Close', exact: true }).click()
    await page.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.locator('.c-options-modal:visible')
    await expect(
      settings.locator('.c-settings-group:not([data-group="account"]) .c-settings-row'),
    ).toHaveCount(9)
    await expect(
      settings
        .locator('[data-group="account"]')
        .getByRole('button', { name: '修改密码', exact: true }),
    ).toBeVisible()
    await capture(page, 'user-settings', width)
    if (width === 390) {
      await page.locator('.arco-modal:visible .arco-modal-body').evaluate((el) => {
        el.scrollTop = el.scrollHeight
      })
      await capture(page, 'user-settings-bottom', width)
    }
    await page
      .locator('.arco-modal:visible')
      .getByRole('button', { name: '取消', exact: true })
      .click()
    expect(errors).toEqual([])
  })
test('C 本人选项保存、取消、菜单/收藏/查询实际生效，刷新持久化', async ({ page }) => {
  await login(page)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const dialog = page.locator('.arco-modal:visible')
  await dialog.getByRole('textbox', { name: '消息刷新的时间', exact: true }).fill('7')
  await dialog.getByRole('button', { name: '取消', exact: true }).click()
  await page.getByRole('button', { name: '放弃修改', exact: true }).click()
  expect((await (await root.get('/api/c/me/options')).json()).values.REFTIME).toBe('300')
  await page.getByRole('button', { name: '设置', exact: true }).click()
  // Y/N options are switches in the settings dialog (the former 是/否 selects).
  const setOption = async (label: string, on: boolean) => {
    const toggle = dialog.locator(`[aria-label="${label}"]`)
    if ((await toggle.getAttribute('aria-checked')) !== String(on)) await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', String(on))
  }
  for (const label of ['菜单树', '查找框默认收缩']) await setOption(label, true)
  for (const label of ['收藏夹默认展开', '关闭对话框刷新']) await setOption(label, false)
  await dialog.getByRole('textbox', { name: '消息刷新的时间', exact: true }).fill('2')
  await dialog.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.getByText('设置已保存', { exact: true })).toBeVisible()
  await expect(page.getByRole('navigation', { name: '树状菜单' })).toBeVisible()
  await expect(page.locator('.c-tree-menu details').first()).not.toHaveAttribute('open')
  await menu(page, '定时器')
  await expect(page.locator('.query-fields')).toBeHidden()
  await page.getByRole('button', { name: /◂ 查询条件/ }).click()
  await expect(page.locator('.query-fields')).toBeVisible()
  await filterName(page, triggerName)
  let listReads = 0
  page.on('request', (request) => {
    if (request.method() === 'GET' && new URL(request.url()).pathname === '/api/data/sys_trigger')
      listReads++
  })
  await page.getByRole('button', { name: `打开记录 ${triggerID}`, exact: true }).click()
  const beforeClose = listReads
  await page.locator('.object-modal').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(page.locator('.object-modal')).toBeHidden()
  expect(listReads).toBe(beforeClose)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await setOption('关闭对话框刷新', true)
  await dialog.getByRole('button', { name: '确定', exact: true }).click()
  await expect(dialog).toBeHidden()
  await page.getByRole('button', { name: `打开记录 ${triggerID}`, exact: true }).click()
  const beforeRefresh = listReads
  await page.locator('.object-modal').getByRole('button', { name: '关闭', exact: true }).click()
  await expect.poll(() => listReads).toBe(beforeRefresh + 1)
  await page.reload()
  await expect(page.getByRole('navigation', { name: '树状菜单' })).toBeVisible()
  expect((await (await root.get('/api/c/me/options')).json()).values.REFTIME).toBe('2')
})
test('C 定时器新增校验、已保存检查与草稿预览、版本冲突', async ({ page }) => {
  await login(page)
  await menu(page, '定时器')
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  const name = 'C-E2E-' + Date.now().toString().slice(-10)
  await objectInput(page, '名称').fill(name)
  await objectInput(page, '定时表达式').fill('invalid')
  await page.getByRole('button', { name: '保存', exact: true }).click()
  await expect(page.locator('.object-modal .error-alert')).toContainText('定时表达式不合法')
  await objectInput(page, '定时表达式').fill('59 59 09 * * ?')
  await page.getByRole('button', { name: '保存', exact: true }).click()
  await expect(
    page.getByText('已保存为草稿，需在‘重新装载系统结构’后生效', { exact: true }),
  ).toBeVisible()
  const record = (
    await (
      await root.get(`/api/data/sys_trigger?filter=${encodeURIComponent(JSON.stringify({ name }))}`)
    ).json()
  ).rows[0]
  expect(record._version).toBe(1)
  const object = page.locator('.object-modal:visible')
  await expect(object.locator('.object-title')).toContainText(`# ${record.id}`)
  await expect(objectInput(page, '定时表达式')).toHaveValue('59 59 09 * * ?')
  await objectInput(page, '定时表达式').fill('0 0 10 * * ?')
  const expressionDialog = page.locator('.arco-modal:visible').filter({
    has: page.getByRole('textbox', { name: '草稿表达式', exact: true }),
  })
  await object
    .locator('.object-form')
    .getByRole('button', { name: '检查表达式', exact: true })
    .click()
  await expect(expressionDialog.locator('pre')).toContainText('59 59 09 * * ?')
  await expressionDialog.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(expressionDialog).toBeHidden()
  await expect(objectInput(page, '定时表达式')).toHaveValue('0 0 10 * * ?')
  await object.getByRole('button', { name: '预览草稿表达式', exact: true }).click()
  await expressionDialog
    .getByRole('textbox', { name: '草稿表达式', exact: true })
    .fill('0 0 10 * * ?')
  await expressionDialog
    .getByRole('button', { name: '预览（不保存、不调度）', exact: true })
    .click()
  await expect(expressionDialog.locator('pre')).toContainText('0 0 10 * * ?')
  await captureModalAtSizes(page, 'cron-preview')
  const saved = await (await root.get(`/api/data/sys_trigger/${record.id}`)).json()
  // List rows expose _version; the single-record read exposes version.
  expect(saved).toMatchObject({ cron: '59 59 09 * * ?', version: record._version })
  await expressionDialog.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(expressionDialog).toBeHidden()
  const response = await write(
    `/data/sys_trigger/${record.id}`,
    { version: record._version - 1, description: 'stale' },
    'PATCH',
  )
  expect(response.status()).toBe(409)
  const deleted = await root.delete(
    `/api/data/sys_trigger/${record.id}?version=${record._version}`,
    {
      headers: { 'X-XHSKY-CSRF': csrf },
    },
  )
  expect(deleted.status()).toBe(200)
})
test('C 程序创建实例、参数默认、运行日志、取消与队列持久启停', async ({ page }) => {
  const handlers = await root.get('/api/c/jobs/handlers')
  expect(handlers.ok(), await handlers.text()).toBeTruthy()
  expect(await handlers.json(), 'E2E API requires the xhsky_testfixtures build').toContainEqual({
    key: 'q4.test.wait',
    version: '1',
  })
  await login(page)
  await menu(page, '任务程序')
  const program = await (await root.get('/api/data/sys_process/972253')).json()
  await filterName(page, program.name)
  await page.getByRole('button', { name: `打开记录 ${program.id}`, exact: true }).click()
  // 创建实例 is a managed field button of the program form (1040), not a toolbar of ObjectActions.
  await page
    .locator('.object-modal:visible .object-form')
    .getByRole('button', { name: '创建实例', exact: true })
    .click()
  const dialog = page.locator('.c-instance-modal:visible')
  await expect(dialog).toBeVisible()
  // Wait for the modal to finish zooming before targeting its queue control.
  // During entry, two stable frames can still precede the transform animation.
  await expect(dialog).not.toHaveClass(/zoom-modal-enter-active/)
  await dialog.locator('[aria-label="实例任务队列"]').click()
  await dialog.locator('.arco-select-option:visible').filter({ hasText: queueName }).click()
  await expect(dialog.getByRole('textbox', { name: '等待毫秒', exact: true })).toHaveValue('2000')
  await dialog.getByRole('textbox', { name: '等待毫秒', exact: true }).fill('5000')
  await captureModalAtSizes(page, 'create-instance')
  await dialog.getByRole('button', { name: '创建实例', exact: true }).click()
  await expect(dialog).toContainText('任务已生成 #')
  await dialog.getByRole('button', { name: '打开任务', exact: true }).click()
  const runNow = page.waitForResponse(
    (response) =>
      response.request().method() === 'POST' &&
      /^\/api\/c\/jobs\/instances\/\d+\/run-now$/.test(new URL(response.url()).pathname),
  )
  await page
    .locator('.object-modal:visible')
    .last()
    .locator('.object-form')
    .getByRole('button', { name: '立刻运行', exact: true })
    .click()
  const runResponse = await runNow
  expect(runResponse.status(), await runResponse.text()).toBe(202)
  const runDialog = page.locator('.c-run-modal:visible')
  await expect(runDialog.getByTestId('c-run-status')).toContainText('running')
  await runDialog.getByRole('button', { name: '取消任务', exact: true }).click()
  await expect(runDialog.getByTestId('c-run-status')).toContainText('cancelled')
  await expect(runDialog.locator('.c-run-logs')).toContainText('任务已取消')
  await captureModalAtSizes(page, 'run-result')
  const record = await (await root.get(`/api/data/sys_processqueue/${queueID}`)).json()
  const started = await write(`/c/jobs/queues/${queueID}/start`, { version: record.version })
  expect(started.status()).toBe(200)
  const current = await (await root.get(`/api/data/sys_processqueue/${queueID}`)).json()
  expect(current.enabled).toBe(true)
  const stopped = await write(`/c/jobs/queues/${queueID}/stop`, { version: current.version })
  expect(stopped.status()).toBe(200)
  expect((await (await root.get(`/api/data/sys_processqueue/${queueID}`)).json()).enabled).toBe(
    false,
  )
})
test('C 参数两个入口、字段限制、只读角色拒绝写、短信本地受理', async ({ page }) => {
  await login(page)
  for (const table of ['sys_param', 'sys_v_param']) {
    const model = await (await root.get('/api/meta/' + table)).json()
    expect(model.mask).toBe(table === 'sys_param' ? 'AMQ' : 'MQ')
  }
  const row = await (await root.get('/api/data/sys_v_param/120260')).json()
  const changed = await write(
    '/data/sys_v_param/120260',
    { version: row.version, value: '本地任务消息' },
    'PATCH',
  )
  expect(changed.status()).toBe(200)
  const effective = await (await root.get('/api/c/parameters/120260/effective')).json()
  expect(effective.effective_value).toBe('本地任务消息')
  const now = await (await root.get('/api/data/sys_v_param/120260')).json()
  const readonly = await write(
    '/data/sys_v_param/120260',
    { version: now.version, name: 'cannot-rename' },
    'PATCH',
  )
  expect(readonly.status()).toBe(403)
  expect((await readonly.json()).error).toBe('字段不可写：name')
  const draft = await write('/data/sys_notice2', {
    msgtype: 'sms',
    title: 'C-E2E 本地短信',
    recipients: JSON.stringify({ addresses: ['local:e2e', 'local:e2e'] }),
    description: '本地验收',
  })
  expect(draft.status()).toBe(201)
  const id = (await draft.json()).id
  const notice = await (await root.get(`/api/data/sys_notice2/${id}`)).json()
  const send = await write(`/c/notices/${id}/send-now`, { version: notice.version })
  expect(send.status()).toBe(202)
  const accepted = await send.json()
  await expect
    .poll(
      async () =>
        (await (await root.get(`/api/data/sys_message/${accepted.message_id}`)).json()).state,
    )
    .toBe('2')
  const message = await (await root.get(`/api/data/sys_message/${accepted.message_id}`)).json()
  expect(message.success_cnt).toBe(1)
  expect(message.recipient_cnt).toBe(2)
  await menu(page, '短信发送状态')
  await page.locator('.b-action-bar').getByRole('button', { name: '立刻发送', exact: true }).click()
  // The original COMMENTS ask for confirmation first.
  const confirm = page.locator('.arco-modal:visible').filter({ hasText: '将选中行复制并立刻发送' })
  await confirm.getByRole('button', { name: '确定', exact: true }).click()
  await expect(
    page.locator('.b-action-bar > .arco-alert').getByText('请勾选要发送的行', { exact: true }),
  ).toBeVisible()
})
test('C 修改密码本人再认证、注销后旧会话拒绝请求', async ({ page }) => {
  const username = 'Cpass' + Date.now()
  fixture(`INSERT INTO xhsky_user(username,display_name,password_hash) SELECT '${username}','本地密码测试',password_hash FROM xhsky_user WHERE id=1;
  INSERT INTO xhsky_group_user(user_id,group_id) SELECT id,2 FROM xhsky_user WHERE username=lower('${username}');`)
  try {
    await login(page, username)
    await menu(page, '短信发送状态')
    await readonlyToolbar(page)
    await expect(page.getByRole('button', { name: '立刻发送', exact: true })).toHaveCount(0)
    await page.getByRole('button', { name: '设置', exact: true }).click()
    await page
      .locator('.arco-modal:visible')
      .getByRole('button', { name: '修改密码', exact: true })
      .click()
    const dialog = page.locator('.arco-modal:visible')
    await captureModalAtSizes(page, 'password')
    await dialog.getByRole('textbox', { name: '当前密码', exact: true }).fill(password)
    await dialog
      .getByRole('textbox', { name: '新密码', exact: true })
      .fill('C-Changed-Password-123')
    await dialog.getByRole('textbox', { name: '确认新密码', exact: true }).fill('mismatch')
    await dialog.getByRole('button', { name: '保存密码', exact: true }).click()
    await expect(dialog).toContainText('两次新密码不一致')
    await dialog
      .getByRole('textbox', { name: '确认新密码', exact: true })
      .fill('C-Changed-Password-123')
    await dialog.getByRole('button', { name: '保存密码', exact: true }).click()
    await expect(page.getByRole('heading', { name: '登录工作空间' })).toBeVisible()
    await login(page, username, 'C-Changed-Password-123')
    const me = await (await page.request.get('/api/me')).json()
    const forbidden = await page.request.post('/api/data/sys_trigger', {
      headers: { 'X-XHSKY-CSRF': me.csrf },
      data: { name: 'forbidden' },
    })
    expect(forbidden.status()).toBe(403)
    expect((await forbidden.json()).error).toBe('没有此表的操作权限')
    await page.goto('/?c-return=1')
    // H2: the reload lands on the first module's page, not necessarily the 表 list.
    await expect(page.getByRole('navigation', { name: '模块导航', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: '退出登录', exact: true })).toBeVisible()
    const oldSession = (await page.context().cookies()).find(
      (cookie) => cookie.name === 'xhsky_session',
    )
    expect(oldSession).toBeDefined()
    const loggedOut = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === '/api/logout' &&
        response.request().method() === 'POST',
    )
    await page.getByRole('button', { name: '退出登录', exact: true }).click()
    expect((await loggedOut).status()).toBe(200)
    await expect(page.getByRole('heading', { name: '登录工作空间' })).toBeVisible()
    expect((await page.request.get('/api/data/sys_trigger')).status()).toBe(401)
    expect(
      (
        await page.request.get('/api/data/sys_trigger', {
          headers: { Cookie: `xhsky_session=${oldSession!.value}` },
        })
      ).status(),
    ).toBe(401)
    await page.goBack()
    await expect(page.getByRole('heading', { name: '登录工作空间' })).toBeVisible()
  } finally {
    fixture(`DELETE FROM ad_user_pref WHERE sys_user_id IN(SELECT id FROM xhsky_user WHERE username='${username}');
    DELETE FROM xhsky_c_option_version WHERE user_id IN(SELECT id FROM xhsky_user WHERE username='${username}');
    DELETE FROM xhsky_group_user WHERE user_id IN(SELECT id FROM xhsky_user WHERE username='${username}');
    DELETE FROM xhsky_session WHERE user_id IN(SELECT id FROM xhsky_user WHERE username='${username}');
    DELETE FROM xhsky_user WHERE username='${username}';`)
  }
})
