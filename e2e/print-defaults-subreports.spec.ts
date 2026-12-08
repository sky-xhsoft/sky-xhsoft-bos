import { e2eSQL, publishMetadata, publishConfigurationChange } from './meta-publish'
import { readFileSync } from 'node:fs'
import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'

test('big-c 完成：P 缺省、参数、关联明细分页、ALLOW_FG 与母版更新', async ({ page }) => {
  test.setTimeout(90000)
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  const csrf = (await (await page.request.get('/api/me')).json()).csrf as string
  const headers = { 'X-XHSKY-CSRF': csrf }
  async function create(table: string, data: Record<string, unknown>) {
    const res = await page.request.post(`/api/data/${table}`, { headers, data })
    expect(res.status(), await res.text()).toBe(201)
    await publishConfigurationChange(page, `/data/${table}`, 'POST')
    return String((await res.json()).id)
  }
  async function upload(id: string, content: string) {
    const res = await page.request.put(`/api/bc/reports/${id}/file`, {
      headers,
      data: { filename: 'synthetic.jrxml', content },
    })
    expect(res.status(), await res.text()).toBe(200)
    await publishMetadata(page)
  }
  async function menu(table: string, label: string) {
    await page.getByRole('textbox', { name: '查找菜单', exact: true }).fill(label)
    await page.locator(`nav[aria-label="菜单搜索结果"] [data-table="${table}"]`).click()
    await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
  }
  const name = `BC2-${Date.now()}`
  const child = await create('re_report', {
    name: name + '-child',
    sys_table_id: 10003,
    reporttype: 'S',
  })
  await upload(
    child,
    `<jasperReport><field name="DBNAME"/><detail><band height="20"><textField><reportElement width="500" height="20"/><textFieldExpression>$F{DBNAME}</textFieldExpression></textField></band></detail></jasperReport>`,
  )
  const raw = `<jasperReport name="合成父表" pageHeight="180"><parameter name="heading"><defaultValueExpression>"关联字段"</defaultValueExpression></parameter><field name="ID"/>
  <title><band height="20"><textField><reportElement width="500" height="20"/><textFieldExpression>$P{heading}</textFieldExpression></textField></band></title>
  <pageHeader><band height="20"><staticText><reportElement width="500" height="20"/><text>重复页眉</text></staticText></band></pageHeader>
  <detail><band height="20"><subreport><reportElement width="500" height="20"/><subreportExpression>"t${child}"</subreportExpression></subreport></band></detail>
  <pageFooter><band height="20"><textField><reportElement width="500" height="20"/><textFieldExpression>"页:" + $V{PAGE_NUMBER}</textFieldExpression></textField></band></pageFooter></jasperReport>`
  const parent = await create('re_report', {
    name,
    sys_table_id: 10010,
    reporttype: 'O',
    allow_fg: 'Y',
  })
  await upload(parent, raw)
  const cross = await create('re_v_cxtab', {
    name: name + '-P',
    sys_table_id: 10010,
    reporttype: 'P',
    re_cxtab_category_id: Number(
      e2eSQL("select id from re_v_cxtab_category where name='客户关系分析'"),
    ),
    sys_processqueue_id: 120250,
  })
  await page.request.delete('/api/bc/print/sys_table/preference', { headers })
  await menu('re_v_cxtab', '报表模板')
  await page.getByRole('button', { name: `打开记录 ${cross}`, exact: true }).click()
  let record = page.locator('.arco-modal:visible').last()
  await record.locator('input[type=file][accept=".jrxml"]').setInputFiles({
    name: 'controlled.jrxml',
    mimeType: 'application/xml',
    buffer: Buffer.from(raw),
  })
  await expect(record.getByRole('status')).toContainText('定义文件已上传')
  await publishMetadata(page)
  await expect(record.getByRole('link', { name: '下载定义文件' })).toHaveAttribute(
    'href',
    `/api/bc/templates/${cross}/file`,
  )
  await record.getByRole('button', { name: '关闭', exact: true }).last().click()
  await menu('sys_table', '表')
  await expect(page.getByRole('button', { name: /^打开记录 / }).first()).toBeVisible()
  const query = page.locator('.query-card')
  const toggle = query.locator('.query-toggle')
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click()
  await query.getByRole('textbox', { name: '名称', exact: true }).fill('RE_REPORT')
  await page
    .locator('.toolbar-query-actions')
    .getByRole('button', { name: '查找', exact: true })
    .click()
  await page.getByRole('button', { name: '打开记录 172000', exact: true }).click()
  record = page.locator('.arco-modal:visible').last()
  // The object toolbar has 打印, as in the original (保存、删除、打印、刷新、更多…).
  await record.getByRole('button', { name: '打印', exact: true }).click()
  const dialog = page.locator('.arco-modal:visible').last()
  await expect(dialog.getByLabel('打印模板', { exact: true })).toHaveValue(`ba${cross}`)
  await dialog.getByLabel('heading', { exact: true }).fill('参数驱动标题')
  await dialog.getByRole('button', { name: '生成预览', exact: true }).click()
  const frame = page.frameLocator('iframe[title="JRXML 打印预览"]')
  await expect(frame.getByText('参数驱动标题', { exact: true })).toBeVisible()
  await expect(frame.getByText('FILEURL', { exact: true })).toBeAttached()
  const count = await frame.locator('.page').count()
  expect(count).toBeGreaterThan(2)
  await expect(frame.getByText('重复页眉', { exact: true })).toHaveCount(count)
  await expect(dialog.getByRole('button', { name: '直接预览', exact: true })).toHaveCount(0)
  await dialog.getByLabel('打印模板', { exact: true }).selectOption(`t${parent}`)
  await expect(dialog.locator('iframe')).toHaveCount(0)
  await dialog.getByLabel('heading', { exact: true }).fill('前台预览标题')
  await dialog.getByRole('button', { name: '直接预览', exact: true }).click()
  await expect(frame.getByText('前台预览标题', { exact: true })).toBeVisible()
  await page.screenshot({ path: `${process.env.VERIFY_DIR}/big-c-complete.png`, fullPage: true })
  await dialog.locator('.arco-modal-close-btn').click()
  await record.getByRole('button', { name: '关闭', exact: true }).last().click()
  const master = await create('re_report', {
    name: name + '-master',
    ismaster: 'Y',
    reporttype: 'O',
  })
  await upload(
    master,
    readFileSync(new URL('../docs/examples/jrxml/list-master.jrxml', import.meta.url), 'utf8'),
  )
  const derived = await create('re_report', {
    name: name + '-derived',
    sys_table_id: 172000,
    reporttype: 'O',
    master_template_id: master,
    auto_update: 'Y',
  })
  await menu('re_report', '自动打印模板')
  await page.getByRole('button', { name: `打开记录 ${derived}`, exact: true }).click()
  record = page.locator('.arco-modal:visible').last()
  await record.getByRole('button', { name: '按主模板更新', exact: true }).click()
  await expect(record.getByRole('status')).toContainText('已按当前授权打印字段生成快照')
  await expect(record.getByRole('link', { name: '下载定义文件' })).toBeVisible()
  const download = await page.request.get(`/api/bc/reports/${derived}/file`)
  expect(download.status()).toBe(200)
  expect(await download.text()).toContain('<field name="name"')
  expect(await download.text()).not.toContain('<!--fields-->')
})
