import { crmRows } from './crm-fixture'
import { test, expect, type Page } from '../web/node_modules/@playwright/test/index.mjs'
import { revealMenu } from './menu'
const verify = process.env.VERIFY_DIR!
// A real 1×1 PNG so the browser decodes the uploaded file.
const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
)
async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('textbox', { name: '用户名', exact: true }).fill('admin')
  await page
    .getByRole('textbox', { name: '密码', exact: true })
    .fill(process.env.XHSKY_ADMIN_PASSWORD!)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.getByRole('heading', { name: '工作首页', exact: true })).toBeVisible()
}

// 字段显示控件 image：上传按钮写入 /api/files/<id>，只读/保存后显示缩略图，点击居中对话框看大图。
test('图片字段直接上传、拒绝 SVG、保存并预览', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await login(page)
  const { contact } = crmRows()
  await revealMenu(page, 'crm_contact')
  await page.locator('aside [data-table="crm_contact"]').last().click()
  await page.getByRole('button', { name: `打开记录 ${contact}`, exact: true }).click()
  const record = page.locator('.record-modal:visible')
  const photo = record.locator('[data-field-key="photo"]')
  await expect(photo.getByRole('button', { name: '上传图片 头像', exact: true })).toBeVisible()

  const chooser = photo.locator('input[type=file]')
  await chooser.setInputFiles({
    name: 'x.png',
    mimeType: 'image/svg+xml',
    buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"/>'),
  })
  await expect(photo.getByRole('alert')).toContainText('格式不支持')
  // The browser's declared type is not trusted: the server sniffs the content.
  await chooser.setInputFiles({
    name: 'x.png',
    mimeType: 'image/png',
    buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>'),
  })
  await expect(photo.getByRole('alert')).toContainText('只支持 PNG、JPEG、GIF、WebP')

  await chooser.setInputFiles({ name: 'photo.png', mimeType: 'image/png', buffer: png })
  const address = photo.getByRole('textbox', { name: '头像', exact: true })
  await expect(address).toHaveValue(/^\/api\/files\/[0-9a-f]{32}$/)
  const thumb = photo.locator('img.field-image')
  await expect(thumb).toHaveAttribute('src', /^\/api\/files\//)
  await expect.poll(() => thumb.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1)
  await page.screenshot({ path: `${verify}/IMG-upload-edit.png` })

  const saved = page.waitForResponse(
    (r) => r.request().method() === 'PATCH' && r.url().includes(`/api/data/crm_contact/${contact}`),
  )
  await record.locator('.object-toolbar').getByRole('button', { name: '保存', exact: true }).click()
  expect((await saved).status()).toBe(200)

  await photo.getByRole('button', { name: '查看大图 头像' }).click()
  const preview = page.locator('.image-preview-modal:visible')
  await expect(preview.locator('img.image-preview-full')).toHaveAttribute('src', /^\/api\/files\//)
  await expect(page.locator('.arco-drawer')).toHaveCount(0)
  await page.screenshot({ path: `${verify}/IMG-upload-preview.png` })
})
