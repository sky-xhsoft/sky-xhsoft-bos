import { publishMetadata, publishConfigurationChange } from './meta-publish'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

const verify = process.env.VERIFY_DIR!
async function login(page: Page, width: number) {
  await page.setViewportSize({ width, height: 900 })
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function call(page: Page, path: string, body?: unknown, method = body ? 'POST' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.fetch('/api' + path, {
    method,
    data: body,
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  if (response.ok()) await publishConfigurationChange(page, path, method)
  return response.json()
}
async function noOverflow(page: Page, root: Locator) {
  const overflow = await root.evaluate((el) =>
    [el, ...el.querySelectorAll('.record-content, .object-form, .group-fields, .field-value')]
      .filter((node) => node.clientWidth && node.scrollWidth > node.clientWidth + 1)
      .map((node) => ({
        class: node.className,
        width: node.clientWidth,
        scroll: node.scrollWidth,
      })),
  )
  expect(overflow).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
}
async function fullControls(root: Locator, expectedCount?: number) {
  const controls = await root
    .locator(
      '.field-value > .control-wrap > .arco-input-wrapper, .field-value > .control-wrap > .arco-input-number, .field-value > .control-wrap > .arco-picker, .field-value > .control-wrap > .arco-textarea-wrapper, .field-value > .control-wrap > .adaptive-select, .field-value > .control-wrap > .reference-control, .field-value > .control-wrap > .json-control, .field-value > .control-wrap > .field-readonly',
    )
    .evaluateAll((els) =>
      els
        .filter((el) => el.getClientRects().length)
        .map((el) => ({
          width: el.getBoundingClientRect().width,
          cell: el.parentElement!.getBoundingClientRect().width,
        })),
    )
  if (expectedCount !== undefined) expect(controls).toHaveLength(expectedCount)
  else expect(controls.length).toBeGreaterThan(3)
  for (const control of controls)
    expect(Math.abs(control.width - control.cell)).toBeLessThanOrEqual(1)
}

for (const width of [1440, 390]) {
  test(`CX 对象控件宽度与 JSON 保存查看 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await login(page, width)
    await menu(page, 'sys_table')
    await page.getByRole('textbox', { name: '名称', exact: true }).fill('SYS_TABLE')
    await page.getByRole('button', { name: '查找', exact: true }).click()
    await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
    const modal = page.locator('.record-modal:visible')
    await expect(modal.locator('[data-field-key="description"] input')).toBeVisible()
    await fullControls(modal)
    await noOverflow(page, modal)
    await page.screenshot({ path: `${verify}/CX-table-edit-${width}.png`, animations: 'disabled' })
    await modal
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()

    const metadata = await call(page, '/meta/sys_limitvalue_group')
    const field = metadata.fields.find((f: { key: string }) => f.key === 'comments')
    expect(field).toBeTruthy()
    const old = await call(page, `/data/sys_column/${field.id}`)
    let id: number | undefined
    try {
      // Configure JSON through the real field editor and select its new option.
      await menu(page, 'sys_column')
      await page.getByRole('button', { name: '更多条件 ▾', exact: true }).click()
      await page.getByRole('textbox', { name: '表内名称', exact: true }).fill('COMMENTS')
      await page.getByRole('textbox', { name: '所在表描述', exact: true }).fill('字段选项组')
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await page.getByRole('button', { name: `打开记录 ${field.id}`, exact: true }).click()
      const display = modal.locator('[data-field-key="displaytype"] .arco-select-view')
      await display.scrollIntoViewIfNeeded()
      await display.click()
      await page
        .locator('.arco-select-option:visible')
        .filter({ hasText: /^JSON$/ })
        .click()
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect(modal.locator('.object-title h1')).toHaveText('编辑字段')
      await expect
        .poll(async () => (await call(page, `/data/sys_column/${field.id}`)).displaytype)
        .toBe('json')
      await publishMetadata(page)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await menu(page, 'sys_limitvalue_group')
      const name = `CX JSON ${width}`
      await page.getByRole('button', { name: '＋ 新增', exact: true }).first().click()
      await modal.locator('[data-field-key="name"] input').fill(name)
      const json = modal.locator('[data-field-key="comments"]')
      const input = json.locator('textarea')
      await input.fill('{bad')
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect(json.locator('[role="alert"]')).toContainText('不是有效的 JSON：')
      await expect(modal.locator('.object-title h1')).toHaveText('新增字段选项组')
      const value = {
        text: '长文本'.repeat(5),
        items: Array.from({ length: 10 }, (_, i) => i),
      }
      expect(JSON.stringify(value, null, 2).length).toBeLessThanOrEqual(field.max_length)
      await input.fill(JSON.stringify(value))
      await json.getByRole('button', { name: '格式化', exact: true }).click()
      await expect(input).toHaveValue(JSON.stringify(value, null, 2))
      await fullControls(modal, 2)
      await noOverflow(page, modal)
      await input.scrollIntoViewIfNeeded()
      await page.screenshot({ path: `${verify}/CX-json-edit-${width}.png`, animations: 'disabled' })
      const saved = page.waitForResponse(
        (r) =>
          r.url().endsWith('/api/data/sys_limitvalue_group') && r.request().method() === 'POST',
      )
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      id = (await (await saved).json()).id
      await expect(modal.locator('.object-title h1')).toHaveText('编辑字段选项组')
      const row = await call(page, `/data/sys_limitvalue_group/${id}`)
      expect(row.comments).toBe(JSON.stringify(value, null, 2))
      expect(row.ownerid_label).toBeTruthy()
      const footer = modal.locator('.object-footer')
      await expect(footer).toContainText(`创建：${row.ownerid_label} `)
      await expect(footer).toContainText(`修改：${row.modifierid_label} `)
      expect(await footer.innerText()).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/)
      expect(await footer.innerText()).not.toMatch(/\dT\d|\.\d{3}/)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      // Reopen in VIEW mode using the real metadata contract.
      const modelRoute = (url: URL) =>
        url.pathname === '/api/meta/sys_limitvalue_group' ||
        (url.pathname.startsWith('/api/data/sys_limitvalue_group') &&
          url.searchParams.get('screen') === '1')
      await page.route(modelRoute, async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        const model = data.model ?? data
        model.display.object.defaultaction = 'VIEW'
        await route.fulfill({ response, json: data })
      })
      await page.getByRole('textbox', { name: '名称', exact: true }).fill(name)
      await page.getByRole('button', { name: '查找', exact: true }).click()
      await page.getByRole('button', { name: `打开记录 ${id}`, exact: true }).click()
      await expect(json.locator('pre')).toBeVisible()
      expect((await json.locator('pre').innerText()).split('\n')).toHaveLength(12)
      await json.getByRole('button', { name: '展开', exact: true }).click()
      await expect(json.locator('pre')).toHaveText(JSON.stringify(value, null, 2))
      await fullControls(modal, 3)
      await noOverflow(page, modal)
      await json.scrollIntoViewIfNeeded()
      await page.screenshot({ path: `${verify}/CX-json-view-${width}.png`, animations: 'disabled' })
      await json.getByRole('button', { name: '收起', exact: true }).click()
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
    } finally {
      if (id) await call(page, `/data/sys_limitvalue_group/${id}`, undefined, 'DELETE')
      await call(page, `/data/sys_column/${field.id}`, { displaytype: old.displaytype }, 'PATCH')
    }
  })
}

for (const width of [1440, 390]) {
  test(`CX 新增编辑查看各类控件撑满单元格 ${width}`, async ({ page }) => {
    await login(page, width)
    for (const mode of ['new', 'edit', 'view']) {
      // Exercise the shared object form with all supported input families and narrow
      // metadata widths, including controls absent from the SYS_TABLE record.
      await page.evaluate(async (mode) => {
        const vuePath = performance
          .getEntriesByType('resource')
          .map((entry) => entry.name)
          .find((name) => /\/deps\/vue\.js(\?|$)/.test(name))!
        const { createApp, h, ref } = await import(vuePath)
        const { default: ObjectForm } = await import('/src/components/object/ObjectForm.vue')
        const root = document.querySelector<HTMLElement>('#app')!
        root.style.display = 'none'
        const previous = document.getElementById('cx-form-fixture') as
          (HTMLElement & { __vue_app__?: { unmount: () => void } }) | null
        previous?.__vue_app__?.unmount()
        previous?.remove()
        const host = document.createElement('div')
        host.id = 'cx-form-fixture'
        Object.assign(host.style, {
          margin: '12px auto',
          width: 'calc(100% - 24px)',
          maxWidth: '1240px',
        })
        document.body.append(host)
        const fields = [
          { key: 'text', label: '文本' },
          { key: 'number', label: '数字', type: 'number' },
          { key: 'date', label: '日期', type: 'date' },
          { key: 'reference', label: '引用', type: 'number', reference: 10010 },
          { key: 'option', label: '下拉', option_group: 144, display_type: 'select' },
          { key: 'password', label: '密码', obtain: 'password' },
          {
            key: 'multiline',
            label: '多行文本',
            display_type: 'textarea',
            display_rows: 4,
            display_cols: 2,
          },
          { key: 'json', label: 'JSON', display_type: 'json', display_cols: 4, display_rows: 6 },
        ].map((field, index) => ({
          id: index + 1,
          original: field.key.toUpperCase(),
          type: 'text',
          mask: '1111111111',
          modifiable: true,
          physical: true,
          display_width: 1,
          ...field,
        }))
        const value = ref({
          text: '宽度检查'.repeat(30),
          number: 123,
          date: '2026-11-15',
          reference: 10010,
          reference_label: '表',
          option: 'json',
          password: 'secret',
          multiline: '多行文本\n第二行',
          json: '{"long":"' + '内容'.repeat(100) + '","valid":true}',
        })
        const app = createApp(() =>
          h(ObjectForm, {
            groups: [{ key: 'all', title: '各类控件', fields }],
            modelValue: value.value,
            isNew: mode === 'new',
            readonly: mode === 'view',
            dirty: false,
            'onUpdate:modelValue': (v: typeof value.value) => {
              value.value = v
            },
          }),
        )
        const existing = (
          root as HTMLElement & {
            __vue_app__: {
              _context: { components: Record<string, unknown> }
              config: { globalProperties: Record<string, unknown> }
            }
          }
        ).__vue_app__
        Object.assign(app._context.components, existing._context.components)
        Object.assign(app.config.globalProperties, existing.config.globalProperties)
        app.mount(host)
      }, mode)
      const fixture = page.locator('#cx-form-fixture')
      await expect(fixture.locator('.object-form')).toBeVisible()
      await fullControls(fixture, 8)
      await noOverflow(page, fixture)
      if (mode !== 'view')
        await expect(fixture.locator('[data-field-key="multiline"] textarea')).toHaveAttribute(
          'rows',
          '4',
        )
      else await expect(fixture.locator('[data-field-key="password"]')).toContainText('******')
      await page.screenshot({
        path: `${verify}/CX-controls-${mode}-${width}.png`,
        animations: 'disabled',
      })
    }
  })
}
