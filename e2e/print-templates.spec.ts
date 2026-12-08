import { publishMetadata, publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect } from '../web/node_modules/@playwright/test/index.mjs'

function sql(query: string) {
  const parsed = new URL(process.env.E2E_DATABASE_URL!)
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
const jrxml = `<jasperReport name="BC 浏览器样例" pageWidth="595" pageHeight="842">
<queryString>select * from forbidden_table</queryString><field name="NAME"/>
<title><band height="30"><staticText><reportElement x="0" y="0" width="400" height="30"/><text>BC 打印凭证</text></staticText></band></title>
<detail><band height="25"><textField><reportElement x="0" y="0" width="500" height="25"/><textFieldExpression>$F{NAME}</textFieldExpression></textField></band></detail>
</jasperReport>`

test('big-c：自动打印模板维护、附件、对象和列表打印、偏好与拒绝', async ({ page }) => {
  test.setTimeout(90000)
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
  const search = page.getByRole('textbox', { name: '查找菜单', exact: true })
  await search.fill('自动打印模板')
  await page.locator('nav[aria-label="菜单搜索结果"] [data-table="re_report"]').click()
  await expect(page.getByRole('heading', { name: '自动打印模板', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '＋ 新增', exact: true }).click()
  const object = page.locator('.arco-modal:visible').last()
  const name = `BC 浏览器模板 ${Date.now()}`
  await object.getByLabel('名称', { exact: true }).fill(name)
  // Select the real SYS_TABLE reference through the field's authorized suggestions.
  const ref = object.getByRole('combobox', { name: '所属表', exact: true })
  await ref.fill('SYS_TABLE')
  await page.getByRole('option').filter({ hasText: 'SYS_TABLE' }).first().click()
  await object.getByRole('button', { name: '保存', exact: true }).click()
  await expect(object.getByRole('button', { name: '上传', exact: true })).toBeVisible()
  await object.locator('input[type=file][accept=".jrxml"]').setInputFiles({
    name: 'browser.jrxml',
    mimeType: 'application/xml',
    buffer: Buffer.from(jrxml),
  })
  await expect(object.getByRole('status')).toContainText('定义文件已上传')
  await publishMetadata(page)
  await expect(object.getByRole('link', { name: '下载定义文件' })).toBeVisible()
  await object.locator('input[type=file][accept=".jrxml"]').setInputFiles({
    name: 'unsupported.jrxml',
    mimeType: 'application/xml',
    buffer: Buffer.from('<jasperReport><subreport/></jasperReport>'),
  })
  await expect(object.getByRole('alert')).toContainText('subreport')
  await object.getByRole('button', { name: '关闭', exact: true }).last().click()
  await search.fill('表')
  await page.locator('nav[aria-label="菜单搜索结果"] [data-table="sys_table"]').click()
  await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
  // Use the displayed first row and verify the same ID reaches the API.
  await page
    .getByRole('button', { name: /^打开记录 / })
    .first()
    .click()
  const record = page.locator('.arco-modal:visible').last()
  // The object toolbar has 打印, as in the original (保存、删除、打印、刷新、更多…).
  await record.getByRole('button', { name: '打印', exact: true }).click()
  const print = page.locator('.arco-modal:visible').last()
  await print.getByLabel('打印模板', { exact: true }).selectOption({ label: `${name} · 单对象` })
  await print.getByRole('button', { name: '生成预览', exact: true }).click()
  await expect(
    page.frameLocator('iframe[title="JRXML 打印预览"]').getByText('BC 打印凭证', { exact: true }),
  ).toBeVisible()
  await expect(
    page.frameLocator('iframe[title="JRXML 打印预览"]').locator('[data-band="detail"]'),
  ).not.toBeEmpty()
  const previewBody = page.frameLocator('iframe[title="JRXML 打印预览"]').locator('body')
  await previewBody.evaluate((body) => {
    body.ownerDocument.defaultView!.print = () => {
      body.dataset.printOpened = 'yes'
    }
  })
  await print.getByRole('button', { name: '打印预览结果', exact: true }).click()
  await expect(previewBody).toHaveAttribute('data-print-opened', 'yes')
  const preferredTemplate = await print.getByLabel('打印模板', { exact: true }).inputValue()
  await print.getByRole('button', { name: '保存打印偏好', exact: true }).click()
  await expect(print).toContainText('已保存本人的打印偏好')
  expect(
    (await (await page.request.get('/api/bc/print/sys_table/templates')).json()).preferred,
  ).toBe(preferredTemplate)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/big-c-preview.png`,
    fullPage: true,
  })
  await print.locator('.arco-modal-close-btn').click()
  await record.getByRole('button', { name: '关闭', exact: true }).last().click()
  const oldPermission = sql(
    'select permission from b_groupperm where group_id=1 and sys_directory_id=110203',
  )
  sql(`insert into b_groupperm(group_id,sys_directory_id,permission) values(1,110203,19)
 on conflict(group_id,sys_directory_id) do update set permission=19`)
  try {
    // Enter with a settled policy/context after publishing the permission fixture.
    // Otherwise the background policy refresh can invalidate an in-flight preview.
    await page.reload()
    await expect(search).toBeVisible()
    await search.fill('表')
    await page.locator('nav[aria-label="菜单搜索结果"] [data-table="sys_table"]').click()
    await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: /^打开记录 / }).first()).toBeVisible()
    await page
      .getByRole('checkbox', { name: /toggle row selection/ })
      .first()
      .check()
    await page.getByRole('button', { name: '更多操作', exact: true }).first().hover()
    await page
      .locator('.arco-dropdown-option:visible')
      .filter({ hasText: /^套打$/ })
      .click()
    // One 套打 entry (original print/options.jsp): the saved JRXML preference is chosen.
    const listPrint = page.locator('.a-more-modal')
    await expect(listPrint.getByLabel('打印模板')).toContainText(name)
    await listPrint.getByRole('button', { name: '生成预览', exact: true }).click()
    await expect(
      page.frameLocator('iframe[title="JRXML 打印预览"]').getByText('BC 打印凭证', { exact: true }),
    ).toBeVisible()
    sql('update b_groupperm set permission=3 where group_id=1 and sys_directory_id=110203')
    await listPrint.getByRole('button', { name: '生成预览', exact: true }).click()
    await expect(listPrint.locator('.arco-alert-error')).toContainText('权限')
    await expect(listPrint.locator('iframe')).toHaveCount(0)
  } finally {
    if (oldPermission)
      sql(
        `update b_groupperm set permission=${Number(oldPermission)} where group_id=1 and sys_directory_id=110203`,
      )
    else sql('delete from b_groupperm where group_id=1 and sys_directory_id=110203')
  }
})
