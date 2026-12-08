import { publishConfigurationChange, publishSQLConfiguration } from './meta-publish'
import { test, expect, request as requests } from '../web/node_modules/@playwright/test/index.mjs'
import { spawn, spawnSync } from 'node:child_process'
import { once } from 'node:events'
import { fileURLToPath } from 'node:url'

function sql(query: string) {
  const database = process.env.E2E_DATABASE_URL!
  const url = new URL(database)
  if (
    !/^xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(url.pathname.slice(1)) ||
    url.username !== 'xhsky_owner'
  )
    throw new Error('isolated XH-SKY E2E database required')
  const result = spawnSync('psql', ['-X', '-At', '-v', 'ON_ERROR_STOP=1'], {
    input: query,
    env: {
      ...process.env,
      PGDATABASE: url.pathname.slice(1),
      PGHOST: url.hostname,
      PGPORT: url.port || '5432',
      PGUSER: url.username,
      PGPASSWORD: decodeURIComponent(url.password),
    },
    encoding: 'utf8',
  })
  if (result.status !== 0) throw new Error(result.stderr)
  publishSQLConfiguration(query)
  return result.stdout.trim()
}

test('M3 跨模块：B 权限、D 提交、C worker 超时与审批人用户选项', async ({ page }) => {
  const baseURL = `http://127.0.0.1:${process.env.API_PORT ?? 8090}`
  const admin = await requests.newContext({ baseURL })
  const login = await admin.post('/api/login', {
    data: { username: 'admin', password: process.env.XHSKY_ADMIN_PASSWORD },
  })
  expect(login.status()).toBe(200)
  const csrf = (await login.json()).csrf
  async function create(table: string, data: unknown) {
    const response = await admin.post('/api/data/' + table, {
      data,
      headers: { 'X-XHSKY-CSRF': csrf },
    })
    expect(response.status(), await response.text()).toBe(201)
    await publishConfigurationChange(admin, '/data/' + table, 'POST')
    return (await response.json()).id as number
  }
  const name = 'M3-' + Date.now()
  const user = Number(
    sql(`INSERT INTO xhsky_user(username,display_name,password_hash)
    SELECT '${name}','M3审批人',password_hash FROM xhsky_user WHERE id=1 RETURNING id;`).split(
      '\n',
    )[0],
  )
  sql(`INSERT INTO xhsky_group_user(user_id,group_id) VALUES(${user},2);
    WITH created AS (INSERT INTO xhsky_group(name) VALUES('${name}') RETURNING id)
    INSERT INTO xhsky_group_user(user_id,group_id) SELECT ${user},id FROM created;
    INSERT INTO b_groupperm(group_id,sys_directory_id,permission)
    SELECT id,973020,5 FROM xhsky_group WHERE name='${name}';`)
  const reviewer = await requests.newContext({ baseURL })
  const signedIn = await reviewer.post('/api/login', {
    data: { username: name, password: process.env.XHSKY_ADMIN_PASSWORD },
  })
  expect(signedIn.status()).toBe(200)
  const reviewerCSRF = (await signedIn.json()).csrf
  const options = await (await reviewer.get('/api/c/me/options')).json()
  const saved = await reviewer.patch('/api/c/me/options', {
    headers: { 'X-XHSKY-CSRF': reviewerCSRF },
    data: {
      version: options.version,
      values: {
        WARN_ON_SUBMIT: 'N',
        ISTREE: 'Y',
        ALERT_SOUND: 'off',
        SEARCH_SHOW: 'Y',
        FAV_SHOW: 'N',
        REFRESH_PORTAL_GRID: 'Y',
        MESSAGES_RELOADTIME: '0',
        REFTIME: '1',
        LOCAL_CASHIER_SIGN: 'N',
      },
    },
  })
  expect(saved.status(), await saved.text()).toBe(200)
  const workflow = await create('au_process', {
    name,
    sys_table_id: 973000,
    priority: 999999,
    filterobj: JSON.stringify({ name }),
  })
  const phase = await create('au_phase', {
    name,
    au_process_id: workflow,
    orderno: 10,
    permit_num: 1,
    waittime: 1,
    timeout_action: 'R',
  })
  await create('au_phase_user', { au_phase_id: phase, sys_user_id: user })
  const document = await create('q4_test_document', { name, amount_cents: 12345 })
  const submitted = await reviewer.post('/api/d/actions', {
    headers: { 'X-XHSKY-CSRF': reviewerCSRF, 'Idempotency-Key': name },
    data: { action: 'submit', table: 'q4_test_document', id: document, version: 1 },
  })
  expect(submitted.status(), await submitted.text()).toBe(200)
  const result = await submitted.json()
  expect(result.status).toBe(3)
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill(name)
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  await expect(page.getByRole('navigation', { name: '树状菜单' })).toBeVisible()
  await expect(page.locator('.c-tree-menu details').first()).not.toHaveAttribute('open')
  await expect(
    page.locator('.d-inbox-card').getByRole('button', { name, exact: true }),
  ).toBeVisible()
  // Advance only persisted clocks. The API never invokes D's timeout handler.
  sql(`UPDATE au_phaseinstance SET deadline=now()-interval '1 second' WHERE id=${result.phaseId};
    UPDATE xhsky_c_job_run SET next_attempt_at=now()-interval '1 second'
    WHERE handler_key='workflow.timeout' AND (params->>'phase_id')::bigint=${result.phaseId};`)
  const worker = spawn(
    process.env.XHSKY_BIN ?? fileURLToPath(new URL('../bin/xh-sky-e2e', import.meta.url)),
    ['worker'],
    {
      cwd: fileURLToPath(new URL('../server', import.meta.url)),
      env: { ...process.env, DATABASE_URL: process.env.E2E_DATABASE_URL, XHSKY_WORKERS: '2' },
      stdio: 'ignore',
    },
  )
  try {
    await expect
      .poll(() =>
        sql(`SELECT status FROM xhsky_c_job_run WHERE handler_key='workflow.timeout'
      AND (params->>'phase_id')::bigint=${result.phaseId};`),
      )
      .toBe('succeeded')
    expect(sql(`SELECT au_state FROM q4_test_document WHERE id=${document};`)).toBe('R')
    expect(
      sql(`SELECT count(*) FROM xhsky_c_job_attempt WHERE run_id IN(SELECT id FROM xhsky_c_job_run
      WHERE handler_key='workflow.timeout' AND (params->>'phase_id')::bigint=${result.phaseId}) AND status='succeeded';`),
    ).toBe('1')
    // REFTIME and REFRESH_PORTAL_GRID apply to the actual workflow inbox without clicking refresh.
    await expect(
      page.locator('.d-inbox-card').getByRole('button', { name, exact: true }),
    ).toHaveCount(0)
    const feed = await (await reviewer.get('/api/c/me/feed')).json()
    expect(feed.items.some((item: { id: string }) => item.id.startsWith('notice:'))).toBe(true)
    const denied = await reviewer.post('/api/c/jobs/queues/120280/start', {
      headers: { 'X-XHSKY-CSRF': reviewerCSRF },
      data: { version: 1 },
    })
    expect(denied.status()).toBe(403)
  } finally {
    if (worker.exitCode === null && worker.signalCode === null) {
      const exited = once(worker, 'exit')
      worker.kill('SIGTERM')
      await exited
    }
    await admin.dispose()
    await reviewer.dispose()
  }
})
