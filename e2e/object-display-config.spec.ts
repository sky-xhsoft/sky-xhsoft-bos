import { publishSQLConfiguration } from './meta-publish'
import { execFileSync } from 'node:child_process'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'

function sql(query: string) {
  const target = new URL(process.env.E2E_DATABASE_URL!)
  // Same isolation rule as scripts/e2e.sh: only the disposable E2E database may be written.
  if (
    !/^\/xhsky_e2e(?:_[a-z][a-z0-9]{0,15})?$/.test(target.pathname) ||
    target.username !== 'xhsky_owner'
  )
    throw new Error('Isolated xhsky_e2e* database required')
  const result = execFileSync('psql', [target.toString(), '-X', '-qAt', '-v', 'ON_ERROR_STOP=1'], {
    input: query,
    encoding: 'utf8',
  }).trim()
  publishSQLConfiguration(query)
  return result
}
function literal(value: unknown) {
  return value === null ? 'null' : "'" + String(value).replaceAll("'", "''") + "'"
}
async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}

for (const width of [1440, 390]) {
  test(`cfg-b 字段跨列、行数、字符宽度、备注与保存 ${width}`, async ({ page }) => {
    const keys = ['displayrows', 'displaycols', 'displaywidth', 'comments', 'show_comments']
    const previous = JSON.parse(
      sql(`select json_agg(c) from (
      select id,${keys.join(',')} from sys_column where sys_table_id=10010
      and dbname in ('DESCRIPTION','URL','FILTER','PROPS','COMMENTS')
    ) c`),
    ) as Record<string, unknown>[]
    const record = JSON.parse(
      sql('select row_to_json(t) from (select description from sys_table where id=10010) t'),
    )
    try {
      sql(`update sys_column set displayrows=3,displaycols=2,displaywidth=34,
        comments='<b>字段说明</b>：这是字段旁的小号说明文字。',show_comments='Y'
        where sys_table_id=10010 and dbname='DESCRIPTION';
        update sys_column set displayrows=1,displaycols=99,displaywidth=8,
        comments='不应显示的备注',show_comments='N' where sys_table_id=10010 and dbname='URL';
        update sys_column set displayrows=null,displaycols=null,displaywidth=null,
        comments='空开关不显示',show_comments=null where sys_table_id=10010 and dbname='FILTER';
        update sys_column set displayrows=1,displaycols=1,displaywidth=12
        where sys_table_id=10010 and dbname='PROPS';
        update sys_column set displayrows=null,displaycols=null,displaywidth=null
        where sys_table_id=10010 and dbname='COMMENTS';`)
      await page.setViewportSize({ width, height: 900 })
      await login(page)
      const response = await page.request.get('/api/meta/sys_table')
      expect(response.ok()).toBeTruthy()
      const model = await response.json()
      expect(model.fields.find((f: { key: string }) => f.key === 'description')).toMatchObject({
        display_rows: 3,
        display_cols: 2,
        display_width: 34,
        show_comments: true,
        comments: '<b>字段说明</b>：这是字段旁的小号说明文字。',
      })
      expect(model.fields.find((f: { key: string }) => f.key === 'filter')).toMatchObject({
        display_rows: 6,
        display_cols: 2,
        display_width: 60,
        show_comments: false,
      })
      await page.getByRole('button', { name: '系统管理', exact: true }).click()
      await revealMenu(page, 'sys_table')
      await page.locator('aside [data-table="sys_table"]').last().click()
      await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
      const modal = page.locator('.object-modal')
      const field = (key: string) => modal.locator(`[data-field-key="${key}"]`)
      const description = field('description')
      await expect(description.locator('textarea')).toHaveAttribute('rows', '3')
      await expect(description.locator('textarea')).toHaveAttribute('cols', '34')
      expect(
        await description
          .locator('.arco-textarea-wrapper')
          .evaluate((el) => (el as HTMLElement).style.width),
      ).toBe('34ch')
      const textareaSize = await description.locator('textarea').evaluate((el) => {
        const style = getComputedStyle(el)
        return { height: el.clientHeight, lines: parseFloat(style.lineHeight) * 3 }
      })
      expect(textareaSize.height).toBeGreaterThanOrEqual(textareaSize.lines)
      expect(textareaSize.height).toBeLessThan(textareaSize.lines + 20)
      await expect(description.locator('.field-comment')).toHaveText(
        '<b>字段说明</b>：这是字段旁的小号说明文字。',
      )
      await expect(description.locator('.field-comment b')).toHaveCount(0)
      await expect(field('url').locator('.field-comment')).toHaveCount(0)
      await expect(field('filter').locator('.field-comment')).toHaveCount(0)
      // I5: scope-condition opens in the visual editor; the raw text area is behind the toggle.
      await field('filter').getByRole('button', { name: '切换到 JSON' }).click()
      await expect(field('filter').locator('textarea')).toHaveAttribute('rows', '6')
      await expect(field('filter').locator('textarea')).toHaveAttribute('cols', '60')
      // PROPS / COMMENTS are textarea in the original (0841): one row stays a textarea.
      await expect(field('props').locator('textarea')).toHaveAttribute('rows', '1')
      await expect(field('comments').locator('textarea')).toBeVisible()
      const layout = await modal.locator('.object-field').evaluateAll((fields) =>
        fields.map((el) => {
          const box = el.getBoundingClientRect()
          const grid = el.parentElement!.getBoundingClientRect()
          return {
            key: el.getAttribute('data-field-key'),
            span: getComputedStyle(el).gridColumnStart,
            contained: box.left >= grid.left - 1 && box.right <= grid.right + 1,
          }
        }),
      )
      expect(layout.every((f) => f.contained)).toBeTruthy()
      expect(layout.find((f) => f.key === 'description')!.span).toBe(
        `span ${width === 390 ? 1 : 2}`,
      )
      expect(layout.find((f) => f.key === 'url')!.span).toBe(`span ${width === 390 ? 1 : 4}`)
      const urlWidths = await field('url').evaluate((el) => ({
        input: el.querySelector('.arco-input-wrapper')!.getBoundingClientRect().width,
        available: el.querySelector('.control-wrap')!.getBoundingClientRect().width,
      }))
      // CX6: object controls fill their cell; display_width still describes metadata.
      expect(Math.abs(urlWidths.input - urlWidths.available)).toBeLessThanOrEqual(1)
      await description.locator('textarea').fill('cfg-b 第一行\n第二行')
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '保存', exact: true })
        .click()
      await expect(modal.locator('.object-navigation .dirty-state')).toHaveCount(0)
      const saved = await (await page.request.get('/api/data/sys_table/10010')).json()
      expect(saved.description).toBe('cfg-b 第一行\n第二行')
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
        .toBe(0)
      await expect(modal.locator('.record-content')).toBeVisible()
      await page.screenshot({
        path: `${process.env.VERIFY_DIR}/cfg-b-${width}.png`,
        animations: 'disabled',
      })
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
    } finally {
      for (const row of previous)
        sql(
          `update sys_column set ${keys.map((key) => `${key}=${literal(row[key])}`).join(',')} where id=${Number(row.id)};`,
        )
      sql(`update sys_table set description=${literal(record.description)} where id=10010;`)
    }
  })
}

test('cfg-b 对象显示配置三列、窄屏降列和只读备注', async ({ page }) => {
  const old = JSON.parse(
    sql(`select json_build_object('config',sys_objuiconf_id,
    'comments',(select comments from sys_column where sys_table_id=10010 and dbname='DESCRIPTION'),
    'flag',(select show_comments from sys_column where sys_table_id=10010 and dbname='DESCRIPTION'))
    from sys_table where id=10010`),
  )
  const configID = Number(
    sql(`insert into sys_objuiconf
    (id,name,tableparamname,pkparamname,cols,defaultaction,isactive,ispublic,ownerid)
    select coalesce(max(id),0)+1,'cfg-b 三列只读','table','id',3,'VIEW','Y','Y',1
    from sys_objuiconf returning id`),
  )
  try {
    sql(`update sys_table set sys_objuiconf_id=${configID} where id=10010;
      update sys_column set comments='只读字段说明',show_comments='Y'
      where sys_table_id=10010 and dbname='DESCRIPTION';`)
    await login(page)
    const model = await (await page.request.get('/api/meta/sys_table')).json()
    expect(model.display.object.cols).toBe(3)
    expect(model.display.object.defaultaction).toBe('VIEW')
    await page.getByRole('button', { name: '系统管理', exact: true }).click()
    await revealMenu(page, 'sys_table')
    await page.locator('aside [data-table="sys_table"]').last().click()
    for (const width of [1440, 1000, 390]) {
      await page.setViewportSize({ width, height: 900 })
      await page.getByRole('button', { name: '打开记录 10010', exact: true }).click()
      const modal = page.locator('.object-modal')
      const description = modal.locator('[data-field-key="description"]')
      await expect(description.locator('.field-readonly')).toBeVisible()
      await expect(description.locator('.field-comment')).toHaveText('只读字段说明')
      const columns = width === 1440 ? 3 : width === 1000 ? 2 : 1
      expect(
        await modal
          .locator('.group-fields')
          .first()
          .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length),
      ).toBe(columns)
      await expect(modal.locator('[data-field-key="url"]')).toHaveCSS(
        'grid-column-start',
        `span ${Math.min(2, columns)}`,
      )
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
        .toBe(0)
      await modal
        .locator('.object-toolbar')
        .getByRole('button', { name: '关闭', exact: true })
        .click()
    }
  } finally {
    sql(`update sys_table set sys_objuiconf_id=${literal(old.config)} where id=10010;
      update sys_column set comments=${literal(old.comments)},show_comments=${literal(old.flag)}
      where sys_table_id=10010 and dbname='DESCRIPTION';
      delete from sys_objuiconf where id=${configID};`)
  }
})
