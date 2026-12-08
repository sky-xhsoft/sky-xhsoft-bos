import { expectDetailToolbar } from './detail-toolbar'
import { dismissNotifications } from './screenshot'
import { crmItem, crmRows, enableManualQuoteApproval } from './crm-fixture'
import { e2eSQL, publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

const verifyDir = process.env.VERIFY_DIR!

async function call(page: Page, path: string, data?: unknown, method = data ? 'PATCH' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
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
async function shot(page: Page, name: string, width: number) {
  await dismissNotifications(page)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX3-6-${name}-${width}.png`,
    animations: 'disabled',
  })
}
async function closeObject(object: Locator) {
  await object.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(object).toBeHidden()
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}

for (const width of [1440, 390]) {
  test(`联系人字段、动作、偏好、关联页签与日志 ${width}`, async ({ page }) => {
    const errors: string[] = [],
      navigations: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('framenavigated', (f) => {
      if (f === page.mainFrame()) navigations.push(f.url())
    })
    await login(page, width)
    const { contact } = crmRows()
    await menu(page, 'crm_contact')
    await expect(
      page.locator('main').getByRole('button', { name: '联系人链接', exact: true }),
    ).toBeVisible()
    await page.getByRole('button', { name: `打开记录 ${contact}`, exact: true }).click()
    const object = page.locator('.record-modal:visible')
    await expect(object.locator('[data-field-key="name"] input')).toHaveValue('夹具联系人甲')
    await expect(object.locator('[data-field-key="birthday"]')).toBeVisible()
    await expect(object.locator('[data-field-key="photo"]')).toBeVisible()
    await object.getByRole('button', { name: '已检查联系人', exact: true }).click()
    await expect(page.locator('.arco-message').filter({ hasText: '已检查联系人' })).toBeVisible()
    await object.getByRole('button', { name: '打开任务程序', exact: true }).click()
    const process = page.locator('.arco-modal:visible').filter({ hasText: '创建任务实例' })
    await process.getByRole('button', { name: '取消', exact: true }).click()
    const pref = object.locator('.one-to-one-child:visible')
    await object.getByRole('tab', { name: /联系人偏好/ }).click()
    await expect(pref.locator('[data-field-key="notes"] textarea')).toHaveValue('偏好邮件')
    await shot(page, 'contact', width)
    await object.getByRole('tab', { name: /报价单/ }).click()
    const child = object.locator('.child-card-standalone')
    await expect(child.getByTestId('page-range')).toContainText('共 1 条')
    await expectDetailToolbar(child, width)
    await object.getByRole('tab', { name: '操作日志', exact: true }).click()
    await expect(object.locator('.object-logs')).toBeVisible()
    await object.getByRole('button', { name: '关闭联系人', exact: true }).click()
    await expect(object).toBeHidden()
    expect(errors).toEqual([])
    expect(navigations).toEqual([new URL('/', page.url()).href])
  })
}

test('CX3-6 报价行计算、人工审批通知与取消提交', async ({ page }) => {
  test.setTimeout(180000)
  await login(page, 1440)
  const { account, product } = crmRows()
  const created = await call(
    page,
    '/data/crm_quote',
    { account_id: account, discount_pct: 40, valid_until: '2035-12-31T23:59:59Z' },
    'POST',
  )
  const path = '/data/crm_quote/' + created.id
  const restoreApproval = await enableManualQuoteApproval(page)
  try {
    expect(Number((await call(page, path)).subtotal)).toBe(0)
    await menu(page, 'crm_quote')
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page.getByRole('button', { name: `打开记录 ${created.id}`, exact: true }).click()
    const object = page
      .locator('.record-modal:visible')
      .filter({ hasNot: page.locator('.d-audit-toolbar') })
    const inline = object.locator('.child-card-inline')
    await inline.getByRole('button', { name: '新增行', exact: true }).click()
    const rowForm = inline.locator('.new-row-form')
    const reference = rowForm.getByRole('combobox', { name: '产品', exact: true })
    await reference.fill('FIXTURE-P')
    await reference.press('Tab')
    await expect(reference).toHaveAttribute('title', '测试产品')
    for (const [label, value] of [
      ['行号', '10'],
      ['数量', '2'],
      ['行折扣率', '40'],
    ]) {
      await rowForm
        .locator('label')
        .filter({ hasText: new RegExp('^' + label) })
        .locator('input')
        .fill(value)
    }
    await rowForm.getByRole('button', { name: '保存行', exact: true }).click()
    await expect.poll(async () => Number((await call(page, path)).subtotal)).toBe(120)
    const lines = await call(
      page,
      `/data/crm_quote_line?parent_table=crm_quote&parent_id=${created.id}`,
    )
    expect(lines.rows).toHaveLength(1)
    expect(lines.rows[0].product_id).toBe(product)
    expect((await call(page, path)).review_required).toBe('Y')
    // The line calculation commits a new version of the quote outside this editor.
    await rowForm.getByRole('button', { name: '取消行', exact: true }).click()
    const toolbar = object.locator('.object-toolbar')
    await toolbar.getByRole('button', { name: '刷新', exact: true }).click()
    // H6: CRM amount fields carry display_props.format {"symbol":"¥ ","thousands":true}.
    await expect(object.locator('[data-field-key="subtotal"] .field-readonly')).toHaveText('¥ 120')
    const submitted = page.waitForResponse(
      (response) =>
        response.request().method() === 'POST' &&
        new URL(response.url()).pathname === '/api' + path + '/submit',
    )
    await object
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
    await expect
      .poll(async () =>
        (await call(page, '/me/notifications')).approval.some(
          (n: { table: string; document_id: number }) =>
            n.table === 'crm_quote' && n.document_id === created.id,
        ),
      )
      .toBe(true)
    await object.getByRole('button', { name: '审批记录', exact: true }).click()
    const audit = page.locator('.d-audit-modal:visible')
    await expect(audit.getByRole('button', { name: '批准(A)', exact: true })).toBeEnabled()
    await audit.getByLabel('审批批复').fill('演示数据：批准')
    page.once('dialog', (dialog) => dialog.accept())
    await audit.getByRole('button', { name: '批准(A)', exact: true }).click()
    await expect.poll(async () => Number((await call(page, path)).review_status)).toBe(2)
    await audit.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(audit).toHaveCount(0)
    await expect(object.getByRole('button', { name: '取消提交', exact: true })).toBeVisible()
    await expect(
      object.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
    ).toHaveCount(0)
    await expect(
      object.locator('.child-card-inline').getByRole('button', { name: '新增行', exact: true }),
    ).toHaveCount(0)
    await shot(page, 'workflow-approved', 1440)
    const readonlyChild = object.locator('.child-card-inline')
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 })
      await readonlyChild.locator('.template-toolbar').scrollIntoViewIfNeeded()
      await expectDetailToolbar(readonlyChild, width)
      await expect(readonlyChild.locator('.toolbar-record-actions button')).toHaveText(['刷新'])
      await expect(
        readonlyChild.getByRole('switch', { name: '编辑模式', exact: true }),
      ).toHaveCount(0)
      await page.screenshot({
        path: `${verifyDir}/CX3-9-demo-readonly-${width}.png`,
        animations: 'disabled',
      })
    }
    await page.setViewportSize({ width: 1440, height: 1000 })
    await object.getByRole('button', { name: '取消提交', exact: true }).click()
    await page
      .locator('.arco-modal:visible')
      .filter({ hasText: '取消提交后单据回到未提交状态' })
      .getByRole('button', { name: '确定', exact: true })
      .click()
    await expect.poll(async () => Number((await call(page, path)).review_status)).toBe(1)
    await expect(toolbar.getByRole('button', { name: '提交', exact: true })).toBeVisible()
    await closeObject(object)
  } finally {
    await restoreApproval()
    // A failed assertion can leave the quote under the approval write lock.
    // Keep its history so that cleanup does not mask the original test failure.
    if (Number((await call(page, path)).review_status) === 1)
      e2eSQL(
        `delete from crm_quote_line where quote_id=${Number(created.id)};delete from crm_quote where id=${Number(created.id)}`,
      )
  }
})

for (const width of [1440, 390]) {
  test(`CX3-8 联系人偏好随主表保存、空态新建与只读 ${width}`, async ({ page }) => {
    test.setTimeout(180000)
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await login(page, width)
    const { contact, preference } = crmRows()
    const empty = Number(e2eSQL("select id from crm_contact where name='夹具联系人乙'"))
    const parentPath = '/data/crm_contact/' + contact
    const prefPath = '/data/crm_contact_pref/' + preference
    const metaPath = '/data/sys_table/' + crmItem('crm_contact_pref')
    const original = await call(page, prefPath),
      parent = await call(page, parentPath),
      metadata = await call(page, metaPath)
    const relation = '/data/sys_refbytable/' + crmItem('relation.contact.quote')
    const previous = await call(page, relation)
    const object = page.locator('.record-modal:visible')
    const inline = object.locator('.child-card-inline')
    const child = inline.locator('.one-to-one-child')
    const select = async () => {
      const tab = inline.getByRole('tab', { name: /联系人偏好/ })
      await tab.scrollIntoViewIfNeeded()
      await tab.click()
      await expect(child).toHaveAttribute('aria-busy', 'false')
    }
    const screenshot = async (name: string) => {
      await inline
        .locator('.child-sections')
        .evaluate((el) => el.scrollIntoView({ block: 'start' }))
      await expect(page.locator('.arco-message:visible')).toHaveCount(0)
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        .toBe(true)
      await page.screenshot({
        path: `${process.env.VERIFY_DIR}/CX3-8-${name}-${width}.png`,
        animations: 'disabled',
      })
    }
    try {
      await call(page, relation, { displaymode: 'I' })
      await menu(page, 'crm_contact')
      await page.getByRole('button', { name: `打开记录 ${contact}`, exact: true }).click()
      await select()
      // The embedded 联系人偏好 form also has a notes field (沟通说明); the master's 备注 comes first.
      await object
        .locator('.object-fields-area [data-field-key="notes"] textarea')
        .first()
        .fill(`主对象联合保存 ${width}`)
      await select()
      await expect(
        object.locator('.object-sections').getByRole('tab', { name: /联系人偏好/ }),
      ).toHaveCount(0)
      expect(
        await inline.evaluate((el) => {
          const form = el.closest('fieldset')?.querySelector('.object-card')
          return !!form && !!(form.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING)
        }),
      ).toBe(true)
      await expect(child.locator('[data-field-key="notes"] textarea')).toHaveValue(original.notes)
      await expect(child.locator('.list-grid, .new-row-card')).toHaveCount(0)
      await expect(child.locator('[data-field-key="contact_id"] input')).toHaveCount(0)
      await expect(child.locator('[data-field-key="channel"]')).toBeVisible()
      await child.locator('[data-field-key="notes"] textarea').fill(`内嵌联合保存 ${width}`)
      await inline.getByRole('tab', { name: /报价单/ }).click()
      await expect(inline.getByRole('tab', { name: /联系人偏好/ })).toHaveAttribute(
        'aria-selected',
        'true',
      )
      await expect
        .poll(() =>
          inline.locator('.child-sections').evaluate((nav) => {
            const active = nav.querySelector('[aria-selected="true"]')!.getBoundingClientRect()
            const bounds = nav.getBoundingClientRect()
            return active.left >= bounds.left - 1 && active.right <= bounds.right + 1
          }),
        )
        .toBe(true)
      const requests: string[] = []
      page.on('request', (request) => {
        if (
          request.method() === 'PATCH' &&
          /\/api\/data\/crm_contact(?:_pref)?\//.test(request.url())
        )
          requests.push(new URL(request.url()).pathname)
      })
      const saved = page.waitForResponse(
        (r) =>
          r.url().includes(`/api/data/crm_contact_pref/${preference}?`) &&
          r.request().method() === 'PATCH',
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      expect((await saved).status()).toBe(200)
      await expect(child).toHaveAttribute('aria-busy', 'false')
      expect(requests).toEqual(['/api' + parentPath, '/api' + prefPath])
      expect((await call(page, parentPath)).notes).toBe(`主对象联合保存 ${width}`)
      expect((await call(page, prefPath)).notes).toBe(`内嵌联合保存 ${width}`)
      await screenshot('saved')
      await inline.getByRole('tab', { name: /报价单/ }).click()
      await expect(inline.getByTestId('page-range')).toContainText('共 1 条')
      await select()
      await expect(child.locator('[data-field-key="notes"] textarea')).toHaveValue(
        `内嵌联合保存 ${width}`,
      )
      await closeObject(object)

      await page.getByRole('button', { name: `打开记录 ${empty}`, exact: true }).click()
      await select()
      await expect(child).toContainText('暂无联系人偏好')
      await screenshot('empty')
      await child.getByRole('button', { name: '新建联系人偏好', exact: true }).click()
      await expect(child.locator('[data-field-key="notes"] textarea')).toBeVisible()
      await child.locator('[data-field-key="notes"] textarea').fill(`空态新建 ${width}`)
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect(
        child.getByRole('alert').filter({ hasText: '首选沟通渠道为必填项' }).first(),
      ).toBeVisible()
      await child.locator('[data-field-key="channel"] .arco-select').click()
      await page.locator('.arco-select-option:visible').first().click()
      const created = page.waitForResponse(
        (r) => r.url().includes('/api/data/crm_contact_pref?') && r.request().method() === 'POST',
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      expect((await created).status()).toBe(201)
      await expect(child.locator('[data-field-key="contact_id"] input')).toHaveCount(0)
      const rows = await call(
        page,
        `/data/crm_contact_pref?parent_table=crm_contact&parent_id=${empty}`,
      )
      expect(rows.total).toBe(1)
      const row = await call(page, `/data/crm_contact_pref/${rows.rows[0].id}`)
      expect(row.contact_id).toBe(empty)
      expect(row.notes).toBe(`空态新建 ${width}`)
      await screenshot('created')
      await closeObject(object)

      e2eSQL(`delete from crm_contact_pref where contact_id=${empty} and id=${Number(row.id)}`)
      await call(page, metaPath, { mask: 'Q' })
      await page.getByRole('button', { name: `打开记录 ${contact}`, exact: true }).click()
      await select()
      await expect(child.locator('[data-field-key="notes"] textarea')).toHaveCount(0)
      await expect(child.getByRole('button', { name: /^(保存|删除|进入编辑)/ })).toHaveCount(0)
      await screenshot('readonly')
      await expect(object.getByText('有未保存的修改', { exact: true })).toHaveCount(0)
      await closeObject(object)
      await page.getByRole('button', { name: `打开记录 ${empty}`, exact: true }).click()
      await select()
      await expect(child).toContainText('暂无联系人偏好')
      await expect(child.getByRole('button', { name: '新建联系人偏好', exact: true })).toHaveCount(
        0,
      )
      await closeObject(object)
      expect(errors).toEqual([])
    } finally {
      await call(page, relation, { displaymode: previous.displaymode })
      await call(page, metaPath, { mask: metadata.mask })
      const rows = await call(
        page,
        `/data/crm_contact_pref?parent_table=crm_contact&parent_id=${empty}`,
      )
      for (const row of rows.rows)
        e2eSQL(`delete from crm_contact_pref where id=${Number(row.id)} and contact_id=${empty}`)
      await call(page, prefPath, { notes: original.notes })
      await call(page, parentPath, { notes: parent.notes })
    }
  })
}
