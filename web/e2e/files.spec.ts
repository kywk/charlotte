import { expect, test, type Page } from '@playwright/test'

test.describe.configure({ mode: 'parallel' })
const shots = process.env.SCREENSHOT_DIR
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=', 'base64')
const jpeg = Buffer.concat([Buffer.from([0xff, 0xd8, 0xff, 0xe0]), Buffer.from('synthetic')])
const pdf = Buffer.from('%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n')
const text = Buffer.from('送出後出現錯誤\n追蹤碼 d4e5f6\n錯誤碼 E2048\n')

async function login(page: Page, username: string) {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill('TestFilesWorkbench')
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
}

// Desktop and phone width, each in both themes.
async function capture(page: Page, name: string) {
  if (!shots) return
  const size = page.viewportSize()!
  for (const theme of ['深色', '淺色']) {
    for (const width of [1280, 390]) {
      await page.setViewportSize({ width, height: 900 })
      await page.waitForTimeout(400)
      await page.screenshot({ animations: 'disabled', path: `${shots}/${name}-${theme === '深色' ? 'light' : 'dark'}-${width}.png`, fullPage: true })
    }
    await page.setViewportSize(size)
    await page.getByRole('button', { name: theme + '模式' }).click()
  }
}

const file = (page: Page, name: string) => page.getByRole('list', { name: '附件清單' }).getByRole('listitem').filter({ hasText: name })

test('上傳三種檔案，帶入並修正線索後受理', async ({ page }) => {
  await login(page, 'alice')
  await page.getByRole('link', { name: '新增報案' }).click()
  const description = '合成附件受理'
  await page.getByLabel('操作描述').fill(description)
  await page.getByLabel('錯誤碼', { exact: true }).fill('E-KEEP')
  await page.getByLabel('選擇檔案').setInputFiles([
    { name: 'log.txt', mimeType: 'text/plain', buffer: text },
    { name: 'screen.png', mimeType: 'image/png', buffer: png },
  ])
  await expect(page.getByText('已自動儲存草稿')).toBeVisible()
  const dropped = await page.evaluateHandle(content => {
    const data = new DataTransfer()
    data.items.add(new File([content], 'report.pdf', { type: 'application/pdf' }))
    return data
  }, pdf.toString())
  await page.getByText('選擇檔案，或拖放到這裡').dispatchEvent('drop', { dataTransfer: dropped })
  for (const name of ['log.txt', 'screen.png', 'report.pdf'])
    await expect(file(page, name).getByText('可使用', { exact: true })).toBeVisible({ timeout: 15000 })

  // A page load drops everything in memory. The draft still has its attachments.
  await page.reload()
  await page.getByText(description).locator('..').getByRole('button', { name: '接續草稿' }).click()
  await expect(page.getByRole('list', { name: '附件清單' }).getByRole('listitem')).toHaveCount(3)
  await page.getByLabel('錯誤碼', { exact: true }).fill('E-KEEP')

  const log = file(page, 'log.txt')
  await expect(log.getByRole('checkbox', { name: '同意送往外部辨識服務' })).toHaveCount(0)
  await log.getByRole('button', { name: '讀取線索' }).click()
  await expect(log.getByLabel('追蹤碼前綴（辨識）')).toHaveValue('d4e5f6')
  await expect(page.getByLabel('追蹤碼前綴', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('錯誤碼', { exact: true })).toHaveValue('E-KEEP')
  await expect(log.getByText('表單目前為　E-KEEP')).toBeVisible()
  await log.getByRole('button', { name: '帶入追蹤碼前綴' }).click()
  await expect(page.getByLabel('追蹤碼前綴', { exact: true })).toHaveValue('d4e5f6')
  await capture(page, 'intake')

  const report = file(page, 'report.pdf')
  await report.getByLabel('辨識方式').selectOption('multimodal')
  const consent = report.getByRole('checkbox', { name: '同意送往外部辨識服務' })
  await expect(consent).not.toBeChecked()
  await report.getByRole('button', { name: '開始辨識' }).click()
  await expect(report.getByRole('alert')).toContainText('勾選同意後才能送出')
  await consent.check()
  const sent = page.waitForRequest(request => request.url().endsWith('/recognitions'))
  await report.getByRole('button', { name: '開始辨識' }).click()
  expect((await sent).postDataJSON()).toEqual({ method: 'multimodal', allowExternal: true })
  await expect(report.getByLabel('錯誤碼（辨識）')).toHaveValue('E1024', { timeout: 15000 })

  const screen = file(page, 'screen.png')
  const local = page.waitForRequest(request => request.url().endsWith('/recognitions'))
  await screen.getByRole('button', { name: '開始辨識' }).click()
  expect((await local).postDataJSON()).toEqual({ method: 'ocr', allowExternal: false })
  const code = screen.getByLabel('錯誤碼（辨識）')
  await expect(code).toHaveValue('E1024', { timeout: 15000 })
  await code.fill('E1025')
  await code.press('Enter')
  await expect(page.getByRole('heading', { name: '新增報案' })).toBeVisible()
  await expect(page.getByRole('heading', { name: /已受理/ })).toHaveCount(0)
  await screen.getByRole('button', { name: '取代錯誤碼' }).click()
  await expect(page.getByLabel('錯誤碼', { exact: true })).toHaveValue('E1025')

  await report.getByRole('checkbox', { name: '隨案件送出' }).uncheck()
  await expect(report.getByText('受理後會刪除這個附件')).toBeVisible()
  await page.getByRole('button', { name: '受理', exact: true }).click()
  await page.getByRole('heading', { name: /已受理/ }).getByRole('link').click()
  await expect(page.getByRole('heading', { name: description })).toBeVisible()
  await expect(file(page, 'screen.png')).toBeVisible()
  await expect(file(page, 'report.pdf')).toHaveCount(0)
  const download = page.waitForEvent('download')
  await file(page, 'log.txt').getByRole('button', { name: '下載 log.txt' }).click()
  expect((await download).suggestedFilename()).toBe('log.txt')
  await page.getByLabel('選擇檔案').setInputFiles({ name: 'later.txt', mimeType: 'text/plain', buffer: text })
  await expect(file(page, 'later.txt').getByText('可使用', { exact: true })).toBeVisible({ timeout: 15000 })
  await capture(page, 'case')
})

test('辨識逾時後改人工輸入仍可受理', async ({ page }) => {
  test.setTimeout(90000)
  await login(page, 'alice')
  await page.getByRole('link', { name: '新增報案' }).click()
  await page.getByLabel('操作描述').fill('合成辨識逾時')
  await page.getByLabel('選擇檔案').setInputFiles([
    { name: 'slow.jpg', mimeType: 'image/jpeg', buffer: jpeg },
    { name: 'fake.png', mimeType: 'image/png', buffer: Buffer.from([0, 1, 2]) },
  ])
  await expect(file(page, 'fake.png').getByRole('alert')).toContainText('只接受 PNG、JPEG、PDF')
  const slow = file(page, 'slow.jpg')
  await slow.getByRole('button', { name: '開始辨識' }).click({ timeout: 15000 })
  await expect(slow.getByText('辨識中，可先填寫其他欄位')).toBeVisible()
  await slow.getByRole('button', { name: '停止等候' }).click()
  let polls = 0
  page.on('request', request => { if (request.url().includes('/api/v1/jobs/')) polls++ })
  await page.waitForTimeout(4000)
  expect(polls).toBe(0)
  await slow.getByRole('button', { name: '繼續查看結果' }).click()
  await expect(slow.getByText('辨識逾時')).toBeVisible({ timeout: 45000 })
  await expect(slow.getByText('請改用人工輸入，表單可照常受理')).toBeVisible()
  await page.getByLabel('錯誤碼', { exact: true }).fill('E-MANUAL')
  await page.getByRole('button', { name: '受理', exact: true }).click()
  await expect(page.getByRole('heading', { name: /已受理/ })).toBeVisible()
})

test('另一位使用者看不到草稿附件', async ({ page, browser }) => {
  await login(page, 'alice')
  await page.getByRole('link', { name: '新增報案' }).click()
  await page.getByLabel('操作描述').fill('合成私人草稿')
  const answered = page.waitForResponse(response => response.url().endsWith('/api/v1/attachments'))
  await page.getByLabel('選擇檔案').setInputFiles({ name: 'private.txt', mimeType: 'text/plain', buffer: text })
  const { id } = await (await answered).json()
  await expect(file(page, 'private.txt').getByText('可使用', { exact: true })).toBeVisible({ timeout: 15000 })
  expect((await page.request.get('/api/v1/attachments/' + id)).status()).toBe(200)

  const other = await (await browser.newContext()).newPage()
  await login(other, 'bob')
  await other.getByRole('link', { name: '新增報案' }).click()
  await expect(other.getByText('尚無草稿')).toBeVisible()
  await expect(other.locator('body')).not.toContainText('private.txt')
  for (const path of ['', '/content'])
    expect((await other.request.get('/api/v1/attachments/' + id + path)).status()).toBe(404)
  await other.context().close()
})
