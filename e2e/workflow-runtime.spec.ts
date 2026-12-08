import { crmRows, enableManualQuoteApproval } from './crm-fixture'
import { e2eSQL as sql, publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

const verify = process.env.VERIFY_DIR!
const password = process.env.XHSKY_ADMIN_PASSWORD!
async function login(page: Page) {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page.getByRole('textbox', { name: '密码', exact: true }).fill(password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
function approvalInbox(page: Page) {
  return page.getByRole('region', { name: '待办', exact: true })
}
async function setAssigned(page: Page, assigned: boolean) {
  const checkbox = page.getByRole('checkbox', { name: '已转派', exact: true })
  if ((await checkbox.isChecked()) !== assigned)
    await page.locator('.d-view-switch .arco-checkbox').click()
  await expect(checkbox).toBeChecked({ checked: assigned })
}
async function selectRow(row: Locator) {
  const checkbox = row.getByRole('checkbox')
  if (!(await checkbox.isChecked())) await row.locator('.arco-checkbox').click()
  await expect(checkbox).toBeChecked()
}
async function request(page: Page, path: string, body?: Record<string, unknown>, method?: string) {
  const result = await page.evaluate(
    async ({ path, body, method }) => {
      const user = await (await fetch('/api/me')).json()
      const response = await fetch('/api' + path, {
        method: method ?? (body ? 'POST' : 'GET'),
        headers: {
          'Content-Type': 'application/json',
          'X-XHSKY-CSRF': user.csrf,
          'Idempotency-Key': crypto.randomUUID(),
        },
        body: body ? JSON.stringify(body) : undefined,
      })
      const data = await response.json()
      if (!response.ok) throw new Error(`${response.status}: ${JSON.stringify(data)}`)
      return data
    },
    { path, body, method },
  )
  await publishConfigurationChange(page, path, method ?? (body ? 'POST' : 'GET'))
  return result
}
async function flow(page: Page, name: string) {
  const process = await request(page, '/data/au_process', {
    name,
    sys_table_id: 973000,
    filterobj: JSON.stringify({ name }),
  })
  const phase = await request(page, '/data/au_phase', {
    name: name + '-阶段',
    au_process_id: process.id,
    orderno: 10,
    permit_num: 1,
  })
  await request(page, '/data/au_phase_user', {
    au_phase_id: phase.id,
    sys_user_id: 1,
  })
}
async function createPending(page: Page, name: string) {
  await flow(page, name)
  const doc = await request(page, '/data/q4_test_document', {
    name,
    amount_cents: 12800,
    description: '合成验收单据',
  })
  const result = await request(page, '/d/actions', {
    action: 'submit',
    table: 'q4_test_document',
    id: doc.id,
    version: 1,
  })
  expect(result.status).toBe(3)
  await page.getByRole('button', { name: '刷新待办', exact: true }).click()
  return { id: doc.id as number, phase: result.phaseId as number }
}
async function capture(page: Page, name: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await page.evaluate(() => {
      window.scrollTo(0, 0)
      document.querySelectorAll('.arco-modal-body').forEach((el) => {
        el.scrollTop = 0
      })
    })
    await expect(page.locator('.arco-message')).toHaveCount(0)
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
      .toBeLessThanOrEqual(0)
    if (name === 'history' && width === 390)
      await page.getByTestId('workflow-history').scrollIntoViewIfNeeded()
    if (name === 'approved') await page.locator('.d-comment').first().scrollIntoViewIfNeeded()
    await page.screenshot({
      path: `${verify}/D-runtime-${name}-${width}.png`,
      fullPage: !(await page.locator('.arco-modal:visible').count()),
      animations: 'disabled',
    })
  }
  await page.setViewportSize({ width: 1440, height: 1000 })
}
async function resetSyntheticInbox(page: Page) {
  // Withdraw only the synthetic pending documents left by this suite. The
  // workflow runtime updates the document, round and phase together.
  const pending = JSON.parse(
    sql(`select coalesce(json_agg(json_build_object('id',id,'version',version)), '[]')
      from q4_test_document where status=3 and name like 'D-E2E-%'`),
  ) as { id: number; version: number }[]
  for (const { id, version } of pending) {
    await request(page, '/d/actions', {
      action: 'withdraw',
      table: 'q4_test_document',
      id,
      version,
    })
  }
  const settings = await request(page, '/d/settings')
  if (settings.isOut) {
    await request(page, '/d/actions', {
      action: 'settings',
      isOut: false,
      version: settings.version,
    })
  }
  await page.getByRole('button', { name: '刷新待办', exact: true }).click()
}

test('D 运行时：报价审批、首页待办和意见批注', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await login(page)
  await resetSyntheticInbox(page)
  const { account, product } = crmRows()
  const apply = await request(page, '/data/crm_quote', {
    account_id: account,
    valid_until: '2035-12-31T23:59:59Z',
  })
  const path = `/data/crm_quote/${apply.id}`
  const restoreApproval = await enableManualQuoteApproval(page)
  try {
    await request(page, '/data/crm_quote_line', {
      quote_id: apply.id,
      product_id: product,
      line_no: 10,
      quantity: 2000,
    })
    const created = await request(page, path)
    const name = String(created.quote_no)
    expect(Number(created.total_amount)).toBeGreaterThan(100000)
    expect(created.review_required).toBe('Y')
    await revealMenu(page, 'crm_quote')
    await page.locator('aside [data-table="crm_quote"]').last().click()
    await page.getByRole('button', { name: `打开记录 ${apply.id}`, exact: true }).click()
    const record = page.locator('.record-modal:visible')
    await expect(record.locator('[data-field-key="review_required"] .field-readonly')).toHaveText(
      'Y',
    )
    const submitted = page.waitForResponse(
      (response) =>
        response.request().method() === 'POST' &&
        new URL(response.url()).pathname === '/api' + path + '/submit',
    )
    await record
      .locator('.object-toolbar')
      .getByRole('button', { name: '提交', exact: true })
      .click()
    await page
      .locator('.arco-modal:visible')
      .filter({ hasText: '提交后不能再修改' })
      .getByRole('button', { name: '确定', exact: true })
      .click()
    const submitResponse = await submitted
    expect(submitResponse.ok(), await submitResponse.text()).toBeTruthy()
    expect((await submitResponse.json()).message).toBe('单据待审批')
    await expect(
      record.locator('.object-toolbar').getByRole('button', { name: '审批记录', exact: true }),
    ).toBeVisible()
    await capture(page, 'document')
    await record
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await page.getByRole('link', { name: 'XH-SKY 首页', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '刷新待办', exact: true }).click()
    const pendingQuote = approvalInbox(page).getByRole('button', { name, exact: true })
    await expect(pendingQuote).toBeVisible()
    await capture(page, 'inbox')
    await pendingQuote.click()
    const audit = page.locator('.d-audit-modal:visible')
    await expect(audit.getByRole('button', { name: '批准(A)', exact: true })).toBeEnabled()
    await expect(audit.getByRole('button', { name: '保存', exact: true })).toHaveCount(0)
    await capture(page, 'audit')
    await page.getByRole('button', { name: '查看工作流', exact: true }).click()
    await expect(page.getByTestId('workflow-history')).toContainText('第 1 轮')
    await capture(page, 'history')
    await page.getByLabel('新增批注').fill('请核对报价金额')
    await page.getByRole('button', { name: '添加批注', exact: true }).click()
    await expect(page.locator('.d-comment')).toContainText('请核对报价金额')
    await page.getByLabel('审批批复').fill('已核对，同意')
    await page.getByRole('button', { name: '批准(A)', exact: true }).click()
    await expect(page.getByText('审批已通过，提交程序执行完成', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: '批准(A)', exact: true })).toBeDisabled()
    await expect(page.locator('.d-comment').first()).toContainText('(批准)已核对，同意')
    await capture(page, 'approved')
    await page
      .locator('.d-audit-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await expect(pendingQuote).toHaveCount(0)
    const document = await request(page, path)
    expect(document.quote_state).toBe('APPROVED')
    expect(Number(document.review_status)).toBe(2)
    const comments = await request(
      page,
      // Record IDs can coincide across tables; comments belong to the complete object key.
      '/data/au_comments?filter=' +
        encodeURIComponent(JSON.stringify({ tablename: 'crm_quote', record_id: apply.id })),
    )
    expect(comments.rows.map((r: { content: string }) => r.content)).toEqual([
      '请核对报价金额',
      '(批准)已核对，同意',
    ])
    expect(errors).toEqual([])
  } finally {
    await restoreApproval()
    const current = await request(page, path)
    if (Number(current.review_status) === 3)
      await request(page, '/d/actions', {
        action: 'withdraw',
        table: 'crm_quote',
        id: apply.id,
        version: Number(current._version),
      })
  }
})

test('D 运行时：外出设置取消无写入、自动代理、转派与取消指派', async ({ page }) => {
  await login(page)
  await resetSyntheticInbox(page)
  const delegate = Number(
    sql(`INSERT INTO xhsky_user(username,display_name,password_hash)
    SELECT 'd-e2e-delegate','D验收代理人',password_hash FROM xhsky_user WHERE id=1
    ON CONFLICT(username) DO UPDATE SET isactive=true RETURNING id;`),
  )
  const name = 'D-E2E-代理-' + Date.now()
  await createPending(page, name)
  const before = await request(page, '/d/settings')
  await page.locator('.d-home').getByRole('button', { name: '设置', exact: true }).click()
  const modal = page.locator('.arco-modal:visible').last()
  await expect(modal.getByText('外出设置', { exact: true })).toBeVisible()
  await capture(page, 'settings')
  await modal.getByRole('button', { name: '关闭', exact: true }).click()
  expect((await request(page, '/d/settings')).version).toBe(before.version)
  await page.locator('.d-home').getByRole('button', { name: '设置', exact: true }).click()
  await modal.locator('.arco-select').click()
  await page
    .locator('.arco-select-dropdown:visible .arco-select-option')
    .filter({ hasText: 'D验收代理人' })
    .click()
  await modal.getByRole('button', { name: '置为外出', exact: true }).click()
  await expect(page.getByText('外出中', { exact: true })).toBeVisible()
  expect((await request(page, '/d/settings')).targetId).toBe(delegate)
  await expect(page.getByRole('button', { name, exact: true })).toBeVisible()
  const futureName = 'D-E2E-外出新单-' + Date.now()
  await createPending(page, futureName)
  await expect(page.getByRole('button', { name: futureName, exact: true })).toHaveCount(0)
  await setAssigned(page, true)
  await expect(page.getByRole('button', { name: futureName, exact: true })).toBeVisible()
  await page.locator('.d-home').getByRole('button', { name: '设置', exact: true }).click()
  await modal.getByRole('button', { name: '取消外出', exact: true }).click()
  await expect(page.getByText('外出中', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: futureName, exact: true })).toBeVisible()
  const row = page.locator('.d-grid-scroll tr').filter({
    has: page.getByRole('button', { name: futureName, exact: true }),
  })
  await selectRow(row)
  await page.getByRole('button', { name: '取消指派', exact: true }).click()
  await expect(page.getByTestId('batch-results')).toContainText('恢复原审核人待办')
  await setAssigned(page, false)
  await expect(page.getByRole('button', { name: futureName, exact: true })).toBeVisible()
  await page.locator('.d-inbox-actions .arco-select').click()
  await page
    .locator('.arco-select-dropdown:visible .arco-select-option')
    .filter({ hasText: 'D验收代理人' })
    .click()
  await selectRow(row)
  await page.getByRole('button', { name: '转派', exact: true }).click()
  await expect(page.getByTestId('batch-results')).toContainText('转派完成')
  await setAssigned(page, true)
  await expect(page.getByRole('button', { name: futureName, exact: true })).toBeVisible()
  await capture(page, 'assigned')
})

test('D 运行时：批量驳回、重提新轮次、作废恢复及取消提交', async ({ page }) => {
  await login(page)
  await resetSyntheticInbox(page)
  const inbox = approvalInbox(page)
  let actionRequests = 0
  page.on('request', (r) => {
    if (r.url().endsWith('/d/actions/batch')) actionRequests++
  })
  await inbox.getByRole('button', { name: '批准', exact: true }).click()
  await expect(inbox.getByText('请勾选单据', { exact: true })).toBeVisible()
  expect(actionRequests).toBe(0)
  const name = 'D-E2E-重提-' + Date.now()
  const doc = await createPending(page, name)
  const row = inbox
    .getByRole('row')
    .filter({ has: page.getByRole('button', { name, exact: true }) })
  await selectRow(row)
  await inbox.getByLabel('批复意见').fill('请修订后重提')
  await inbox.getByRole('button', { name: '驳回', exact: true }).click()
  await expect(inbox.getByTestId('batch-results')).toContainText('单据被驳回')
  await capture(page, 'rejected')
  // 演示单据已不在菜单（系统管理不再有演示）：作废、恢复、修改与重提经接口完成。
  const version = async () =>
    Number((await request(page, `/d/documents/q4_test_document/${doc.id}`)).document.version)
  await request(page, '/d/actions', {
    action: 'void',
    table: 'q4_test_document',
    id: doc.id,
    version: await version(),
  })
  await expect(
    request(page, '/d/actions', {
      action: 'submit',
      table: 'q4_test_document',
      id: doc.id,
      version: await version(),
    }),
  ).rejects.toThrow('单据已提交、待审批或已作废')
  await request(page, '/d/actions', {
    action: 'unvoid',
    table: 'q4_test_document',
    id: doc.id,
    version: await version(),
  })
  await request(
    page,
    `/data/q4_test_document/${doc.id}`,
    { description: '已修订', _version: await version() },
    'PATCH',
  )
  const resubmitted = await request(page, '/d/actions', {
    action: 'submit',
    table: 'q4_test_document',
    id: doc.id,
    version: await version(),
  })
  expect(resubmitted.message).toBe('单据待审批')
  await page.getByRole('button', { name: '刷新待办', exact: true }).click()
  await inbox.getByRole('button', { name, exact: true }).click()
  await page.getByRole('button', { name: '查看工作流', exact: true }).click()
  await expect(page.getByTestId('workflow-history')).toContainText('第 1 轮')
  await expect(page.getByTestId('workflow-history')).toContainText('第 2 轮')
  await page.getByRole('button', { name: '批准(A)', exact: true }).click()
  await expect(page.getByText('审批已通过，提交程序执行完成', { exact: true })).toBeVisible()
  await page.locator('.d-audit-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  const cancelled = await request(page, '/d/actions', {
    action: 'unsubmit',
    table: 'q4_test_document',
    id: doc.id,
    version: await version(),
  })
  expect(cancelled.message).toBe('已取消提交，审批历史已保留')
  const detail = await request(page, `/d/documents/q4_test_document/${doc.id}`)
  expect(detail.document.status).toBe(1)
  expect(detail.phases.map((p: { state: string }) => p.state)).toEqual(['R', 'A'])
})

test('Q4b9 旧演示单据退役，审批目标必须明确，报价与模板入口保留', async ({ page }) => {
  await login(page)
  const statuses = await page.evaluate(async () => {
    const me = await (await fetch('/api/me')).json()
    const responses = []
    for (const path of ['/meta/d_demo_document', '/data/d_demo_document', '/meta/d_demo_posting'])
      responses.push((await fetch('/api' + path)).status)
    for (const table of ['', 'd_demo_document'])
      responses.push(
        (
          await fetch('/api/d/actions', {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
              'X-XHSKY-CSRF': me.csrf,
              'Idempotency-Key': crypto.randomUUID(),
            },
            body: JSON.stringify({ action: 'submit', table, id: 1000001, version: 1 }),
          })
        ).status,
      )
    for (const path of ['/meta/crm_quote', '/meta/au_process_tpl', '/d/inbox'])
      responses.push((await fetch('/api' + path)).status)
    return responses
  })
  expect(statuses).toEqual([404, 404, 404, 422, 422, 200, 200, 200])
  expect(sql('select count(*) from sys_table where id=130020')).toBe('0')
  expect(
    sql(
      "select count(*) from pg_class where relname in ('d_demo_document','d_demo_posting','d_demo_document_id_seq')",
    ),
  ).toBe('0')
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 })
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.screenshot({ path: `${verify}/Q4b9-workflow-${width}.png`, fullPage: true })
  }
})
