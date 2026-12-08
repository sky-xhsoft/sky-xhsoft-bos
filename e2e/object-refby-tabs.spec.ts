import { expectDetailToolbar } from './detail-toolbar'
import { e2eSQL, publishConfigurationChange } from './meta-publish'
import { crmItem, crmRows } from './crm-fixture'
import {
  test,
  expect,
  type Page,
  type Locator,
} from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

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
async function call(page: Page, path: string, data?: unknown, method = data ? 'POST' : 'GET') {
  const me = await (await page.request.get('/api/me')).json()
  const r = await page.request.fetch('/api' + path, {
    method,
    data,
    headers: { 'X-XHSKY-CSRF': me.csrf, Origin: new URL(page.url()).origin },
  })
  expect(r.ok(), await r.text()).toBeTruthy()
  if (r.ok()) await publishConfigurationChange(page, path, method)
  return r.json()
}
async function menu(page: Page, table: string) {
  await revealMenu(page, table)
  await page.locator(`aside [data-table="${table}"]`).last().click()
}
async function closeObject(object: Locator) {
  await object.locator('.object-toolbar').getByRole('button', { name: '关闭', exact: true }).click()
  await expect(object).toBeHidden()
}
async function shot(page: Page, object: Locator, name: string, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true)
  expect(await object.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await expect(page.locator('.arco-message:visible')).toHaveCount(0)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/CX3-3-${name}-${width}.png`,
    animations: 'disabled',
  })
}

for (const width of [1440, 390]) {
  test(`CX3-3 报价混合关联表、内嵌增改删与保护 ${width}`, async ({ page }) => {
    test.setTimeout(120000)
    await login(page, width)
    const { account, product } = crmRows()
    const quote = (
      await call(page, '/data/crm_quote', {
        account_id: account,
        valid_until: '2035-12-31T23:59:59Z',
      })
    ).id
    try {
      for (let i = 1; i <= 12; i++)
        await call(page, '/data/crm_quote_line', {
          quote_id: quote,
          product_id: product,
          line_no: i,
          quantity: 2,
        })
      await menu(page, 'crm_quote')
      await page.getByRole('button', { name: `打开记录 ${quote}`, exact: true }).click()
      const object = page.locator('.record-modal:visible')
      const top = object.locator('.object-sections')
      const child = object.locator('.child-card-inline')
      await expect(top.getByRole('tab', { name: /报价行/ })).toHaveCount(0)
      await expect(top.getByRole('tab', { name: '生成的合同 (0)', exact: true })).toBeVisible()
      await expect(child.getByRole('tab', { name: '报价行 (12)', exact: true })).toBeVisible()
      await expect(child.getByTestId('page-range')).toContainText('共 12 条')
      expect(Number((await call(page, `/data/crm_quote/${quote}`)).subtotal)).toBe(2400)
      await child.getByRole('combobox', { name: '每页行数' }).selectOption('20')
      await expect(child.locator('.list-grid .ag-row')).toHaveCount(12)
      await child.getByRole('combobox', { name: '每页行数' }).selectOption('10')
      await child.getByRole('button', { name: '下页', exact: true }).click()
      await expect(child.getByTestId('page-range')).toContainText('共 12 条')
      await child.getByRole('button', { name: '首页', exact: true }).click()
      if (width === 1440) {
        await object.getByRole('button', { name: '放大窗口', exact: true }).click()
        await expect.poll(async () => Math.round((await object.boundingBox())!.width)).toBe(1424)
      } else
        await expect(object.getByRole('button', { name: '放大窗口', exact: true })).toBeHidden()
      await child.getByRole('tab').scrollIntoViewIfNeeded()
      await child.locator('.template-toolbar').scrollIntoViewIfNeeded()
      await expectDetailToolbar(child, width)
      await page.screenshot({
        path: `${process.env.VERIFY_DIR}/CX3-9-quote-I-${width}.png`,
        animations: 'disabled',
      })
      await shot(page, object, 'inline', width)
      await child.getByRole('button', { name: '新增行', exact: true }).click()
      const form = child.locator('.new-row-form')
      await expect(form.getByRole('combobox', { name: '所属报价', exact: true })).toBeDisabled()
      const subject = form.getByRole('combobox', { name: '产品', exact: true })
      await subject.fill('FIXTURE-P')
      await subject.press('Tab')
      await expect(subject).toHaveAttribute('title', '测试产品')
      await form
        .locator('label')
        .filter({ hasText: /^行号 \*/ })
        .locator('input')
        .fill('91')
      await form.locator('label').filter({ hasText: /^数量/ }).locator('input').fill('2')
      // A new-row form is dirty before it has been staged into the grid.
      await top.getByRole('tab', { name: /生成的合同/ }).click()
      await expect(top.getByRole('tab', { name: '对象信息', exact: true })).toHaveAttribute(
        'aria-selected',
        'true',
      )
      await expect(object.locator('.error-alert').first()).toContainText('请先保存或取消子表修改')
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect(
        form
          .locator('label')
          .filter({ hasText: /^行号 \*/ })
          .locator('input'),
      ).toHaveValue('91')
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
      await expect(page.locator('.arco-modal-simple')).toContainText('放弃未保存的修改？')
      await page.getByRole('button', { name: '继续编辑', exact: true }).click()
      await form.getByRole('button', { name: '保存行', exact: true }).click()
      await expect(child.getByRole('tab', { name: '报价行 (13)', exact: true })).toBeVisible()
      const created = await call(
        page,
        `/data/crm_quote_line?parent_table=crm_quote&parent_id=${quote}&filter=${encodeURIComponent(JSON.stringify({ line_no: '91' }))}`,
      )
      const added = created.rows[0].id

      expect((await call(page, `/data/crm_quote_line/${added}`)).quote_id).toBe(quote)
      await child.getByRole('combobox', { name: '每页行数' }).selectOption('20')
      await child.getByRole('button', { name: `编辑行 ${added}`, exact: true }).click()
      await expect(form.locator('.row-editor-title')).toContainText(`编辑行 ${added}`)
      await expect(form.getByRole('combobox', { name: '所属报价', exact: true })).toBeDisabled()
      const panelClass = form
        .locator('label')
        .filter({ hasText: /^行号 \*/ })
        .locator('input')
      await panelClass.fill('92')
      await form
        .locator('.arco-checkbox')
        .filter({ hasText: /^输入后立刻保存$/ })
        .click()
      await form.getByRole('button', { name: '保存行', exact: true }).click()
      expect((await call(page, `/data/crm_quote_line/${added}`)).line_no).toBe(91)
      await child.getByRole('button', { name: /保存修改/ }).click()
      await expect
        .poll(async () => (await call(page, `/data/crm_quote_line/${added}`)).line_no)
        .toBe(92)
      await child.getByRole('button', { name: `编辑行 ${added}`, exact: true }).click()
      await panelClass.fill('91')
      await form
        .locator('.arco-checkbox')
        .filter({ hasText: /^输入后立刻保存$/ })
        .click()
      await shot(page, object, 'Y-edit-panel', width)
      await form.getByRole('button', { name: '保存行', exact: true }).click()
      await child.getByRole('combobox', { name: '每页行数' }).selectOption('10')
      // Filter the child while retaining the relationship's total in its tab label.
      await child.locator('.child-quick-search .arco-select').click()
      await page
        .locator('.arco-select-option:visible')
        .filter({ hasText: /^行号$/ })
        .click()
      await child.getByRole('textbox', { name: '查找值', exact: true }).fill('91')
      await child
        .locator('.child-quick-search')
        .getByRole('button', { name: '查找', exact: true })
        .click()
      await expect(child.getByTestId('page-range')).toContainText('共 1 条')
      await expect(child.getByRole('tab')).toHaveText('报价行 (13)')
      await expect(child.locator('.list-grid .ag-row')).toHaveCount(1)
      const cell = child.getByRole('spinbutton', { name: `编辑行号 ${added}`, exact: true })
      await cell.fill('93')
      await cell.press('Enter')
      await top.getByRole('tab', { name: '操作日志', exact: true }).click()
      await expect(top.getByRole('tab', { name: '对象信息', exact: true })).toHaveAttribute(
        'aria-selected',
        'true',
      )
      await child.getByRole('button', { name: /保存修改/ }).click()
      await expect
        .poll(async () => (await call(page, `/data/crm_quote_line/${added}`)).line_no)
        .toBe(93)
      await expect(child.getByTestId('page-range')).toContainText('共 0 条')
      await child
        .locator('.list-footer')
        .getByRole('button', { name: '清除过滤', exact: true })
        .click()
      await top.getByRole('tab', { name: /生成的合同/ }).click()
      await expect(object.locator('.one-to-one-child:visible')).toContainText('暂无生成的合同')
      await top.getByRole('tab', { name: '对象信息', exact: true }).click()
      // Query the added row, delete it through the existing toolbar and refresh its count.
      await child.locator('.child-quick-search .arco-select').click()
      await page
        .locator('.arco-select-option:visible')
        .filter({ hasText: /^行号$/ })
        .click()
      await child.getByRole('textbox', { name: '查找值', exact: true }).fill('93')
      await child
        .locator('.child-quick-search')
        .getByRole('button', { name: '查找', exact: true })
        .click()
      await expect(child.getByTestId('page-range')).toContainText('共 1 条')
      await expect(child.locator('.list-grid .ag-row')).toHaveCount(1)
      await child.locator(`.ag-row[row-id="${added}"] .ag-selection-checkbox`).click()
      await child
        .locator('.template-toolbar')
        .getByRole('button', { name: '删除', exact: true })
        .click()
      await page
        .locator('.arco-modal-simple')
        .getByRole('button', { name: '确认删除', exact: true })
        .click()
      await expect(child.getByRole('tab', { name: '报价行 (12)', exact: true })).toBeVisible()
      expect(Number((await call(page, `/data/crm_quote/${quote}`)).subtotal)).toBe(2400)
      await closeObject(object)
    } finally {
      e2eSQL(
        `delete from crm_quote_line where quote_id=${Number(quote)};delete from crm_quote where id=${Number(quote)}`,
      )
    }
  })
}

test('多个内嵌页签、未保存对象与放弃草稿', async ({ page }) => {
  await login(page, 1440)
  const path = '/data/sys_refbytable/' + crmItem('relation.account.contact')
  const other = '/data/sys_refbytable/' + crmItem('relation.account.opportunity')
  const rel = await call(page, path)
  const opp = await call(page, other)
  const { account } = crmRows()
  try {
    await call(page, path, { displaymode: 'I', inlinemode: 'Y' }, 'PATCH')
    await call(page, other, { displaymode: 'I' }, 'PATCH')
    await menu(page, 'crm_account')
    await page
      .locator('.data-page-base')
      .getByRole('button', { name: '＋ 新增', exact: true })
      .click()
    const object = page.locator('.record-modal:visible')
    const inline = object.locator('.child-card-inline')
    await expect(inline.getByRole('tab')).toHaveCount(2)
    await inline.getByRole('tab', { name: /商机/ }).click()
    await expect(inline).toContainText('请先保存对象')
    await expect(inline.locator('.data-table')).toHaveCount(0)
    await closeObject(object)
    await page.getByRole('button', { name: `打开记录 ${account}`, exact: true }).click()
    await inline.getByRole('tab', { name: /联系人/ }).click()
    const before = await call(
      page,
      `/data/crm_contact?parent_table=crm_account&parent_id=${account}`,
    )
    await inline.getByRole('button', { name: '新增行', exact: true }).click()
    await inline
      .locator('.new-row-form label')
      .filter({ hasText: /^姓名/ })
      .locator('input')
      .fill('未保存联系人')
    await inline.getByRole('tab', { name: /商机/ }).click()
    await expect(inline.getByRole('tab', { name: /联系人/ })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    await object
      .locator('.object-toolbar')
      .getByRole('button', { name: '关闭', exact: true })
      .click()
    await page.getByRole('button', { name: '放弃修改', exact: true }).click()
    await expect(object).toBeHidden()
    expect(
      (await call(page, `/data/crm_contact?parent_table=crm_account&parent_id=${account}`)).total,
    ).toBe(before.total)
  } finally {
    await call(page, path, { displaymode: rel.displaymode, inlinemode: rel.inlinemode }, 'PATCH')
    await call(page, other, { displaymode: opp.displaymode }, 'PATCH')
  }
})

for (const width of [1440, 390]) {
  test(`报价行的页签与内嵌编辑模式 ${width}`, async ({ page }) => {
    test.setTimeout(300000)
    await login(page, width)
    const { account, product } = crmRows()
    const path = '/data/sys_refbytable/' + crmItem('relation.quote.quote_line')
    const form = '/data/sys_table/' + crmItem('crm_quote_line')
    const rel = await call(page, path),
      table = await call(page, form)
    const object = page.locator('.record-modal:visible')
    const { id: quote } = await call(page, '/data/crm_quote', {
      account_id: account,
      valid_until: '2035-12-31T23:59:59Z',
    })
    try {
      for (const placement of ['I', 'T']) {
        for (const [mode, menuFlag] of [
          ['N', 'Y'],
          ['N', 'N'],
          ['NP', 'N'],
          ['NS', 'Y'],
          ['B', 'N'],
          ['Y', 'N'],
          ['', 'N'],
        ]) {
          const { id: line } = await call(page, '/data/crm_quote_line', {
            quote_id: quote,
            product_id: product,
            quantity: 2,
            line_no: 10,
          })
          await call(page, form, { ismenuobj: menuFlag }, 'PATCH')
          if (mode) await call(page, path, { inlinemode: mode, displaymode: placement }, 'PATCH')
          else
            e2eSQL(
              `update sys_refbytable set inlinemode=null, displaymode='${placement}' where id=${crmItem('relation.quote.quote_line')}`,
            )
          await menu(page, 'crm_quote')
          await page.getByRole('button', { name: `打开记录 ${quote}`, exact: true }).click()
          await object.getByRole('tab', { name: /报价行/ }).click()
          const child = object.locator(
            placement === 'I' ? '.child-card-inline' : '.child-card-standalone',
          )
          const popup = mode === 'NP' || (mode === 'N' && menuFlag === 'Y')
          const panel = mode === 'B' || mode === 'Y'
          await expect(child.locator('.new-row-card')).toHaveCount(panel ? 1 : 0)
          await expect(
            child.getByRole('button', { name: `打开记录 ${line}`, exact: true }),
          ).toHaveCount(popup ? 1 : 0)
          if (popup) {
            await child.getByRole('button', { name: `打开记录 ${line}`, exact: true }).click()
            await expect(
              object.locator('[data-field-key="quote_id"] .field-readonly'),
            ).toBeVisible()
            await object.locator('[data-field-key="quantity"] input').fill('4')
            await object
              .locator('.object-toolbar')
              .getByRole('button', { name: '保存', exact: true })
              .click()
            await expect
              .poll(async () => Number((await call(page, `/data/crm_quote_line/${line}`)).quantity))
              .toBe(4)
            await expect(
              object.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
            ).toBeEnabled()
            await object.getByRole('button', { name: '← 返回', exact: true }).click()
            await object.getByRole('tab', { name: /报价行/ }).click()
            await child.getByRole('button', { name: '＋ 新增', exact: true }).click()
            await expect(
              object.getByRole('heading', { name: '新增报价行', exact: true }),
            ).toBeVisible()
            await expect(
              object.locator('[data-field-key="quote_id"] .field-readonly'),
            ).toBeVisible()
            await object.getByRole('button', { name: '← 返回', exact: true }).click()
          } else if (panel) {
            await child.getByRole('button', { name: `编辑行 ${line}`, exact: true }).click()
            if (mode === 'B') await expect(child).toContainText('当前使用标准行编辑')
            await expect(child.locator('.row-editor-title')).toContainText(String(line))
            await child.getByRole('button', { name: '取消行', exact: true }).click()
          } else {
            await expect(child.getByRole('button', { name: '＋ 新增', exact: true })).toHaveCount(0)
            const quantity = child.getByRole('spinbutton', {
              name: `编辑数量 ${line}`,
              exact: true,
            })
            await quantity.fill('3')
            await quantity.press('Tab')
            const saveChanges = child.getByRole('button', { name: /保存修改/ })
            await saveChanges.click()
            await expect
              .poll(async () => Number((await call(page, `/data/crm_quote_line/${line}`)).quantity))
              .toBe(3)
            await expect(saveChanges).toHaveAccessibleName('保存修改')
            await expect(saveChanges).not.toHaveClass(/arco-btn-loading/)
            if (mode === 'NS') {
              await child.locator(`.ag-row[row-id="${line}"] .ag-selection-checkbox`).click()
              await child
                .locator('.template-toolbar')
                .getByRole('button', { name: '删除', exact: true })
                .click()
              await page
                .locator('.arco-modal-simple')
                .getByRole('button', { name: '确认删除', exact: true })
                .click()
              await expect(
                object.getByRole('tab', { name: '报价行 (0)', exact: true }),
              ).toBeVisible()
            }
          }
          await closeObject(object)
          if (mode !== 'NS') await call(page, `/data/crm_quote_line/${line}`, undefined, 'DELETE')
        }
      }
    } finally {
      e2eSQL(
        `delete from crm_quote_line where quote_id=${Number(quote)};delete from crm_quote where id=${Number(quote)}`,
      )
      await call(page, form, { ismenuobj: table.ismenuobj }, 'PATCH')
      await call(page, path, { inlinemode: rel.inlinemode, displaymode: rel.displaymode }, 'PATCH')
    }
  })
}

test('内嵌位置以 N 和 NP 新增报价行并继承父记录', async ({ page }) => {
  await login(page, 1440)
  const { quote, product: fixtureProduct } = crmRows()
  const form = '/data/sys_table/' + crmItem('crm_quote_line')
  const path = '/data/sys_refbytable/' + crmItem('relation.quote.quote_line')
  const table = await call(page, form),
    rel = await call(page, path)
  const created: number[] = []
  try {
    for (const mode of ['N', 'NP']) {
      await call(page, form, { ismenuobj: mode === 'N' ? 'Y' : 'N' }, 'PATCH')
      await call(page, path, { inlinemode: mode, displaymode: 'I' }, 'PATCH')
      await menu(page, 'crm_quote')
      await page.getByRole('button', { name: `打开记录 ${quote}`, exact: true }).click()
      const object = page.locator('.record-modal:visible')
      await object
        .locator('.child-card-inline')
        .getByRole('button', { name: '＋ 新增', exact: true })
        .click()
      await expect(object.locator('[data-field-key="quote_id"] .field-readonly')).toBeVisible()
      await object.locator('[data-field-key="line_no"] input').fill(String(91 + created.length))
      await object.locator('[data-field-key="quantity"] input').fill('2')
      const product = object.getByRole('combobox', { name: '产品', exact: true })
      await product.fill('FIXTURE-P')
      await object
        .getByRole('listbox', { name: '产品提示', exact: true })
        .getByRole('option')
        .filter({ has: page.getByRole('cell', { name: '测试产品', exact: true }) })
        .click()
      const saved = page.waitForResponse(
        (r) => r.url().includes('/api/data/crm_quote_line?') && r.request().method() === 'POST',
      )
      await object
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      const response = await saved
      expect(response.status()).toBe(201)
      const { id } = await response.json()
      created.push(id)
      const line = await call(page, `/data/crm_quote_line/${id}`)
      expect(line.quote_id).toBe(quote)
      expect(line.product_id).toBe(fixtureProduct)
      await expect(object.getByRole('heading', { name: '编辑报价行', exact: true })).toBeVisible()
      await object.getByRole('button', { name: '← 返回', exact: true }).click()
      await expect(object.locator('.child-card-inline').getByTestId('page-range')).toContainText(
        `共 ${1 + created.length} 条`,
      )
      await closeObject(object)
    }
  } finally {
    for (const id of created) await call(page, `/data/crm_quote_line/${id}`, undefined, 'DELETE')
    await call(page, form, { ismenuobj: table.ismenuobj }, 'PATCH')
    await call(page, path, { displaymode: rel.displaymode, inlinemode: rel.inlinemode }, 'PATCH')
  }
})
