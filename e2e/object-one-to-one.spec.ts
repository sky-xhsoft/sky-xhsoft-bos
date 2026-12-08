import { dismissNotifications } from './screenshot'
import { crmRows } from './crm-fixture'
import { e2eSQL, publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

async function call(
  page: Page,
  path: string,
  data?: unknown,
  method = data ? 'POST' : 'GET',
  status = 200,
) {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(response.status(), await response.text()).toBe(status)
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function close(object: Locator) {
  await object.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(object).toBeHidden()
}
async function profile(object: Locator, placement = 'T') {
  const card = object.locator(placement === 'T' ? '.object-sections' : '.child-card-inline')
  await card.getByRole('tab', { name: /联系人偏好/ }).click()
  const form = object.locator('.one-to-one-child:visible')
  await expect(form).toHaveAttribute('aria-busy', 'false')
  return form
}
async function shot(page: Page, name: string, width: number) {
  await dismissNotifications(page)
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX3-5-${name}-${width}.png`,
    animations: 'disabled',
  })
}
for (const width of [1440, 390]) {
  test(`CX3-5 一对一联系人偏好查看、编辑、主表保存、空态新建与内嵌 ${width}`, async ({ page }) => {
    test.setTimeout(150000)
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    const { contact, preference } = crmRows()
    const empty = Number(e2eSQL("select id from crm_contact where name='夹具联系人乙'"))
    const relation = Number(
      e2eSQL(
        "select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.contact.contact_pref'",
      ),
    )
    const relationPath = `/data/sys_refbytable/${relation}`
    const parentPath = `/data/crm_contact/${contact}`
    const prefPath = `/data/crm_contact_pref/${preference}`
    const originalContact = await call(page, parentPath)
    const original = await call(page, prefPath)
    const settings = await call(page, relationPath)
    expect(settings.assoctype).toBe('1')
    expect(settings.displaymode).toBe('I')
    const object = page.locator('.record-modal:visible')
    const notes = (form: Locator) => form.locator('[data-field-key="notes"] textarea')
    const open = (id: number) =>
      page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
    let created: number | undefined
    try {
      await call(page, relationPath, { displaymode: 'T', inlinemode: 'N' }, 'PATCH')
      await revealMenu(page, 'crm_contact')
      await page.locator('aside [data-table="crm_contact"]').last().click()
      await open(contact)
      let child = await profile(object)
      await expect(child.locator('.list-grid')).toHaveCount(0)
      await expect(child.locator('[data-field-key="contact_id"] input')).toHaveCount(0)
      await expect(notes(child)).toHaveValue(original.notes)
      await notes(child).fill(`单独保存 ${width}`)
      await child.getByRole('button', { name: '保存联系人偏好', exact: true }).click()
      await expect.poll(async () => (await call(page, prefPath)).notes).toBe(`单独保存 ${width}`)
      await shot(page, 'standalone', width)
      await object
        .locator('.object-sections')
        .getByRole('tab', { name: '对象信息', exact: true })
        .click()
      await object
        .locator('.object-fields-area [data-field-key="name"] input')
        .fill(`联系人 CX3-5 ${width}`)
      child = await profile(object)
      await notes(child).fill(`联合保存 ${width}`)
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await page.getByRole('button', { name: '继续编辑', exact: true }).click()
      const writes: string[] = []
      page.on('request', (req) => {
        if (req.method() === 'PATCH') writes.push(new URL(req.url()).pathname)
      })
      const preferenceSaved = page.waitForResponse(
        (response) =>
          response.request().method() === 'PATCH' &&
          new URL(response.url()).pathname === '/api' + prefPath,
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      const preferenceResponse = await preferenceSaved
      expect(preferenceResponse.ok(), await preferenceResponse.text()).toBeTruthy()
      await expect.poll(() => writes).toEqual(['/api' + parentPath, '/api' + prefPath])
      expect((await call(page, parentPath)).name).toBe(`联系人 CX3-5 ${width}`)
      expect((await call(page, prefPath)).notes).toBe(`联合保存 ${width}`)
      await expect(
        object.locator('.object-fields-area [data-field-key="name"] input'),
      ).toBeEnabled()
      await close(object)

      await open(empty)
      child = await profile(object)
      await expect(child).toContainText('暂无联系人偏好')
      await shot(page, 'empty', width)
      await child.getByRole('button', { name: '新建联系人偏好', exact: true }).click()
      await child.locator('[data-field-key="channel"] .arco-select').click()
      await page.locator('.arco-select-option:visible').first().click()
      await notes(child).fill(`联系偏好 ${width}`)
      const saved = page.waitForResponse(
        (r) => r.url().includes('/api/data/crm_contact_pref?') && r.request().method() === 'POST',
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      const response = await saved
      expect(response.status()).toBe(201)
      created = Number((await response.json()).id)
      const scoped = `?parent_table=crm_contact&parent_id=${empty}`
      expect((await call(page, '/data/crm_contact_pref' + scoped)).total).toBe(1)
      await call(page, '/data/crm_contact_pref' + scoped, { channel: 'EMAIL' }, 'POST', 409)
      await expect(child.getByRole('button', { name: '删除联系人偏好', exact: true })).toHaveCount(
        0,
      )
      await expect(child).toHaveAttribute('aria-busy', 'false')
      await expect(
        object.locator('.object-fields-area [data-field-key="name"] input'),
      ).toBeEnabled()
      await close(object)

      await call(
        page,
        relationPath,
        { displaymode: settings.displaymode, inlinemode: settings.inlinemode },
        'PATCH',
      )
      await open(contact)
      child = await profile(object, 'I')
      await expect(notes(child)).toHaveValue(`联合保存 ${width}`)
      await notes(child).fill(`内嵌保存 ${width}`)
      await child.getByRole('button', { name: '保存联系人偏好', exact: true }).click()
      await expect.poll(async () => (await call(page, prefPath)).notes).toBe(`内嵌保存 ${width}`)
      await shot(page, 'inline', width)
      await close(object)
    } finally {
      if (created)
        e2eSQL(`delete from crm_contact_pref where id=${created} and contact_id=${empty}`)
      await call(page, prefPath, { notes: original.notes }, 'PATCH')
      await call(page, parentPath, { name: originalContact.name }, 'PATCH')
      await call(
        page,
        relationPath,
        { displaymode: settings.displaymode, inlinemode: settings.inlinemode },
        'PATCH',
      )
    }
  })
}
