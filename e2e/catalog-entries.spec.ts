import { revealMenu, openTables } from './menu'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
const verify = process.env.VERIFY_DIR ?? '/home/work/sky-work/verify-next-b'
const entries = [
  { table: 'sys_syscommand', label: '系统命令', conditions: [] },
  {
    table: 'sys_subsystem',
    label: '子系统',
    conditions: ['名称', '序号', '网页链接', '图片链接', '备注', '可用'],
  },
  {
    table: 'sys_directory',
    label: '目录',
    conditions: ['名称', '描述', '类别', '位置', '对应表', '可用'],
  },
  {
    table: 'sys_action',
    label: '动作定义',
    conditions: [
      '名称',
      '描述',
      '显示样式',
      '表',
      '子系统(树)',
      '表类别(树)',
      '显示条件',
      '动作类型',
      '可用',
    ],
  },
  {
    table: 'sys_user_attr',
    label: '用户环境变量',
    conditions: ['变量名称', '变量值来源', '描述', '可用'],
  },
  {
    table: 'sys_param',
    label: '系统参数',
    conditions: [
      '名称',
      '描述',
      '值类型',
      '参数类别',
      '值列表',
      '默认值',
      '当前值',
      '是否显示',
      '是否检查',
      '可用',
    ],
  },
  {
    table: 'sys_sequence',
    label: '序号生成器',
    conditions: ['名称', '描述', '格式', '循环方式', '可用'],
  },
  {
    table: 'sys_accordion',
    label: '折叠菜单分类',
    conditions: ['所属表类别', '序号', '菜单名称', '可用'],
  },
  {
    table: 'sys_users',
    label: '用户',
    conditions: ['名称', '邮件', '所属店仓', '可用'],
  },
  { table: 'sys_groups', label: '用户权限', conditions: ['名称', '描述'] },
  {
    table: 'sys_columnsgrade',
    label: '字段访问级别设置',
    conditions: ['表', '字段', '字段访问级别'],
  },
]
async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('button', { name: '系统管理', exact: true }).click()
  await openTables(page)
  await expect(page.getByRole('heading', { name: '表', exact: true })).toBeVisible()
}
async function menu(page: Page, label: string, table: string) {
  await revealMenu(page, table)
  await page.locator('aside.sidebar').locator(`[role=menuitem][data-table="${table}"]`).click()
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible()
}
let testAccordion: number | undefined
test.afterEach(async ({ page }) => {
  if (testAccordion === undefined) return
  const me = await (await page.request.get('/api/me')).json()
  const response = await page.request.delete(`/api/data/sys_accordion/${testAccordion}`, {
    headers: { 'X-XHSKY-CSRF': me.csrf },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  testAccordion = undefined
})
for (const entry of entries) {
  test(`B01 元数据登记：${entry.label}`, async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await login(page)
    if (entry.table === 'sys_accordion') {
      const me = await (await page.request.get('/api/me')).json()
      const response = await page.request.post('/api/data/sys_accordion', {
        headers: { 'X-XHSKY-CSRF': me.csrf },
        data: {
          name: 'B目录验收空分类',
          sys_tablecategory_id: 100,
          orderno: '1',
        },
      })
      expect(response.status()).toBe(201)
      testAccordion = (await response.json()).id
    }
    await menu(page, entry.label, entry.table)
    await expect(page.locator('.query-field > span')).toHaveText(entry.conditions)
    await expect(page.getByRole('button', { name: '＋ 新增', exact: true })).toHaveCount(
      entry.table === 'sys_syscommand' ? 0 : 1,
    )
    await expect(page.getByRole('button', { name: '删除', exact: true })).toHaveCount(
      ['sys_syscommand', 'sys_users', 'sys_param', 'sys_columnsgrade'].includes(entry.table)
        ? 0
        : 1,
    )
    await expect(page.getByRole('button', { name: /^(提交|反提交|批准|驳回|作废)$/ })).toHaveCount(
      0,
    )
    if (entry.table === 'sys_syscommand') {
      await expect(page.locator('.b-command-list > li')).toHaveCount(4)
    } else {
      await expect(page.getByRole('button', { name: /^打开记录 / }).first()).toBeVisible()
    }
    await expect(page.locator('.error-alert')).toHaveCount(0)
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 })
      await page.evaluate(() => window.scrollTo(0, 0))
      await page.screenshot({
        path: `${verify}/B-${entry.table}-${width}.png`,
        fullPage: true,
        animations: 'disabled',
      })
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true)
    }
    if (entry.table === 'sys_syscommand') {
      expect(errors).toEqual([])
      return
    }
    await page.setViewportSize({ width: 1440, height: 1000 })
    await page
      .getByRole('button', { name: /^打开记录 / })
      .first()
      .click()
    const dialog = page.locator('.object-modal:visible')
    await expect(dialog).toBeVisible()
    await expect(
      dialog.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }),
    ).toHaveCount(1)
    await expect(dialog.getByRole('button', { name: '删除对象', exact: true })).toHaveCount(
      ['sys_users', 'sys_param', 'sys_columnsgrade'].includes(entry.table) ? 0 : 1,
    )
    await expect(dialog.locator('.error-alert')).toHaveCount(0)
    if (entry.table === 'sys_users') {
      await expect(dialog.locator('input[type=password]')).toHaveCount(0)
      await expect(dialog.getByText('密码', { exact: true })).toHaveCount(0)
    }
    if (entry.table === 'sys_subsystem') {
      const basic = dialog
        .locator('.group-fields')
        .filter({ has: page.locator('[data-field-key="orderno"]') })
      for (const field of ['mdisp', 'pico', 'mlink', 'iconurl', 'url']) {
        await expect(basic.locator(`[data-field-key="${field}"]`)).toBeVisible()
      }
      await expect(dialog.locator('[data-field-key="ad_sysmodel_id"]')).toHaveCount(0)
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 1000 })
        await dialog.locator('[data-field-key="mdisp"]').scrollIntoViewIfNeeded()
        await page.screenshot({
          path: `${verify}/CX-11-subsystem-${width}.png`,
          animations: 'disabled',
        })
      }
    }
    if (entry.table === 'sys_action') {
      await expect(dialog.locator('[data-field-key="scripts"] textarea')).toBeVisible()
      await expect(dialog.getByText('执行步骤', { exact: true })).toHaveCount(0)
      await expect(dialog.getByText('显示定义', { exact: true })).toBeVisible()
      await expect(dialog.getByText('动作定义', { exact: true })).toBeVisible()
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 1000 })
        await page.screenshot({
          path: `${verify}/B-action-object-${width}.png`,
          animations: 'disabled',
        })
      }
    }
    expect(errors).toEqual([])
  })
}
test('B01 四条系统命令的受控入口', async ({ page }) => {
  const external: string[] = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.hostname !== '127.0.0.1' && url.hostname !== 'localhost') external.push(url.hostname)
  })
  await login(page)
  await menu(page, '系统命令', 'sys_syscommand')
  const commands = page.locator('.b-command-list button')
  const controls = [
    { label: '导出数据结构', role: 'button', name: '下载已发布元数据快照' },
    { label: '重新装载系统结构', role: 'button', name: '校验并重新装载' },
    { label: '登录用户信息', role: 'button', name: '刷新' },
    { label: '使用帮助', role: 'navigation', name: '帮助目录' },
  ] as const
  await expect(commands).toHaveCount(controls.length)
  for (const { label, role, name } of controls) {
    await page.locator('.b-command-list').getByRole('button', { name: label, exact: true }).click()
    const dialog = page.locator('.arco-modal:visible').last()
    await expect(dialog.locator('.arco-modal-title')).toHaveText(label)
    await expect(dialog.getByRole(role, { name, exact: true })).toBeVisible()
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  }
  expect(external).toEqual([])
})

for (const width of [1440, 390]) {
  test(`CX-11 子系统驱动顶栏、登录和元数据菜单，表类别清理 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    await page.goto('/')
    const captions = ['系统管理', '报表分析', '客户关系']
    await expect(page.locator('.login-story p:visible, .mobile-login-modules:visible')).toHaveText(
      captions.join(' · '),
    )
    await page.screenshot({
      path: `${verify}/CX-11-login-${width}.png`,
      animations: 'disabled',
    })

    await login(page)
    await expect(page.getByRole('navigation', { name: '模块导航' }).getByRole('button')).toHaveText(
      captions,
    )
    await revealMenu(page, 'sys_subsystem')
    await expect(page.locator('aside [data-table="sys_subsystem"]')).toBeVisible()
    await expect(page.locator('aside [data-table="ad_sysmodel"]')).toHaveCount(0)
    await page.screenshot({
      path: `${verify}/CX-11-navigation-${width}.png`,
      animations: 'disabled',
    })

    await menu(page, '表类别', 'sys_tablecategory')
    await expect(page.getByRole('gridcell', { name: '其他相关', exact: true })).toHaveCount(1)
    await expect(page.getByRole('gridcell', { name: '报表配置', exact: true })).toHaveCount(0)
    await expect(page.getByRole('gridcell', { name: '打印模板', exact: true })).toHaveCount(0)
    const categories = await page.request.get('/api/data/sys_tablecategory?limit=1')
    expect(categories.ok()).toBe(true)
    await expect(page.getByTestId('page-range')).toContainText(
      `共 ${(await categories.json()).total} 条`,
    )
    expect((await page.request.get('/api/meta/ad_sysmodel')).status()).toBe(404)
    for (const id of [120002, 170900, 170901]) {
      expect((await page.request.get(`/api/data/sys_tablecategory/${id}`)).status()).toBe(404)
    }
    for (const [id, category, table] of [
      [120409, 150099, 14423],
      [170910, 159, 170000],
      [170911, 159, 170100],
      [170912, 159, 170400],
      [150219, 159, 150020],
      [172001, 159, 172000],
    ]) {
      const response = await page.request.get(`/api/data/sys_directory/${id}`)
      expect(response.ok(), await response.text()).toBe(true)
      expect(await response.json()).toMatchObject({
        sys_tablecategory_id: category,
        sys_table_id: table,
      })
    }
    await expect(page.locator('.error-alert')).toHaveCount(0)
    await page.screenshot({
      path: `${verify}/CX-11-categories-${width}.png`,
      animations: 'disabled',
    })
  })
}
