import {
  test,
  expect,
  type Locator,
  type Page,
} from '../web/node_modules/@playwright/test/index.mjs'

async function capture(page: Page, container: Locator, name: string, width: number) {
  await expect(container).toBeVisible()
  // Measure the final layout after Arco finishes its entry scale animation.
  await expect(container).not.toHaveClass(/zoom-modal-enter-active/)
  const box = (await container.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(width)
  expect(await container.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({
    path: `${process.env.VERIFY_DIR}/Q2a-${name}-${width}.png`,
    animations: 'disabled',
  })
}

for (const width of [1440, 390]) {
  test(`Q2a 消息面板和全量条目的展示、键盘标读、空态 ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 })
    const time = new Date().toISOString()
    const feed = {
      approval: [
        {
          key: 'approval:q2a',
          category: 'approval',
          title: '报价申请待审批',
          summary: '请查看本次报价明细',
          time,
          unread: true,
          tone: 'primary',
        },
      ],
      workflow: [
        {
          key: 'workflow:q2a',
          category: 'workflow',
          title: '报价审批已通过',
          summary: '教务管理员已完成审批',
          actor: '教务管理员',
          time,
          unread: true,
          tone: 'success',
        },
      ],
      job: [
        {
          key: 'job:q2a-failed',
          category: 'job',
          title: '导入任务失败',
          summary: '第 3 行的必填字段为空，请检查文件后重试。',
          actor: '系统管理员',
          time,
          unread: true,
          tone: 'danger',
        },
        {
          key: 'job:q2a-done',
          category: 'job',
          title: '导出任务完成',
          summary: '已生成本周授课明细文件',
          time,
          unread: false,
          tone: 'success',
        },
        {
          key: 'job:q2a-wait',
          category: 'job',
          title: '任务等待重试',
          summary: '当前任务正在等待下一次执行',
          time,
          unread: true,
          tone: 'warning',
        },
      ],
    }
    // H8: the panel tabs are the published SYS_NOTIFICATION_SOURCE rows returned with
    // the feed (factory labels 1042, empty texts 1056).
    const sources = [
      {
        key: 'approval',
        category_key: 'approval',
        title: '待我审批',
        empty_text: '没有待您审批的单据',
      },
      {
        key: 'workflow',
        category_key: 'workflow',
        title: '工作流通知',
        empty_text: '暂无工作流通知',
      },
      { key: 'job', category_key: 'job', title: '后台任务', empty_text: '暂无后台任务消息' },
    ]
    const reads: { keys?: string[]; all?: boolean }[] = []
    const limits: string[] = []
    await page.route('**/api/me/notifications?*', (route) => {
      limits.push(new URL(route.request().url()).searchParams.get('limit')!)
      return route.fulfill({
        json: {
          ...feed,
          sources,
          unread: Object.fromEntries(
            Object.entries(feed).map(([category, items]) => [
              category,
              items.filter((item) => item.unread).length,
            ]),
          ),
        },
      })
    })
    await page.route('**/api/me/notifications/read', (route) => {
      const body = route.request().postDataJSON() as { keys?: string[]; all?: boolean }
      reads.push(body)
      for (const items of Object.values(feed))
        for (const item of items) if (body.all || body.keys?.includes(item.key)) item.unread = false
      return route.fulfill({ json: {} })
    })
    await page.goto('/')
    await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
    await page
      .getByRole('textbox', { name: '密码', exact: true })
      .fill(process.env.XHSKY_ADMIN_PASSWORD!)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '消息 4 条未读', exact: true }).click()
    const panel = page.getByRole('region', { name: '消息面板', exact: true })
    await expect(panel.getByRole('button', { name: /报价申请待审批/ })).toBeVisible()
    await panel.locator('.arco-tabs-tab').filter({ hasText: '工作流通知' }).click()
    await expect(panel.getByRole('button', { name: /报价审批已通过/ })).toContainText(
      '教务管理员 ·',
    )
    const nextTab = panel.locator('.arco-tabs-nav-button-right:not(.arco-tabs-nav-button-disabled)')
    if (await nextTab.isVisible()) await nextTab.click()
    await panel.locator('.arco-tabs-tab').filter({ hasText: '后台任务' }).click()
    const failure = panel.getByRole('button', { name: /导入任务失败/ })
    await expect(failure).toHaveClass(/danger unread/)
    await expect(panel.getByRole('button', { name: /导出任务完成/ })).not.toHaveClass(/unread/)
    await capture(page, panel, 'panel', width)
    await failure.focus()
    await page.keyboard.press('Enter')
    await expect.poll(() => reads).toEqual([{ keys: ['job:q2a-failed'] }])
    await expect(failure).not.toHaveClass(/unread/)
    await expect(page.getByRole('button', { name: '消息 3 条未读', exact: true })).toBeVisible()
    await expect(page.locator('.d-audit-modal')).toHaveCount(0)
    await panel.getByRole('button', { name: '查看全部 →', exact: true }).click()
    const modal = page.locator('.notification-modal:visible')
    const active = modal.locator('.arco-tabs-content-item-active')
    await expect(active.locator('.notification-list-full')).toHaveCount(1)
    await expect.poll(() => limits.includes('200')).toBe(true)
    await expect(modal.getByRole('button', { name: /导入任务失败/ })).not.toHaveClass(/unread/)
    await capture(page, modal, 'history', width)
    await modal.getByRole('button', { name: /任务等待重试/ }).click()
    await expect
      .poll(() => reads)
      .toEqual([{ keys: ['job:q2a-failed'] }, { keys: ['job:q2a-wait'] }])
    await modal.getByRole('button', { name: '全部标为已读', exact: true }).click()
    await expect.poll(() => reads.at(-1)).toEqual({ all: true })
    await expect(modal.getByRole('button', { name: '全部标为已读', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: '消息 0 条未读', exact: true })).toBeVisible()
    feed.job.length = 0
    await modal.getByRole('button', { name: '刷新', exact: true }).click()
    await expect(modal.getByText('暂无后台任务消息', { exact: true })).toBeVisible()
    await expect(active.locator('.notification-list')).toHaveCount(0)
    await modal.locator('.arco-modal-close-btn').click()
    await expect(modal).toHaveCount(0)
  })
}
