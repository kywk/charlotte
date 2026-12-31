import { expect, test, type Page } from '@playwright/test'
import { tab } from './support'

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
    await page.evaluate(value => window.dogstackTheme.set(value), theme === '深色' ? 'dark' as const : 'light' as const)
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

  const report = file(page, 'report.pdf')
  await report.getByLabel('辨識方式').selectOption('multimodal')
  const consent = report.getByRole('checkbox', { name: '同意送往外部辨識服務' })
  await expect(consent).not.toBeChecked()
  const service = report.getByRole('combobox', { name: /^辨識服務/ })
  await expect(service.getByRole('option')).toHaveText(['請選擇', 'vision（外部）', 'vision-internal'])
  await report.getByRole('button', { name: '開始辨識' }).click()
  await expect(report.getByRole('alert')).toContainText('請先選擇辨識服務')
  await service.selectOption('vision')
  await capture(page, 'intake')
  await report.getByRole('button', { name: '開始辨識' }).click()
  await expect(report.getByRole('alert')).toContainText('勾選同意後才能送出')
  await consent.check()
  const sent = page.waitForRequest(request => request.url().endsWith('/recognitions'))
  await report.getByRole('button', { name: '開始辨識' }).click()
  expect((await sent).postDataJSON()).toEqual({ method: 'multimodal', allowExternal: true, providerId: 'vision' })
  await expect(report.getByLabel('錯誤碼（辨識）')).toHaveValue('E1024', { timeout: 15000 })

  const screen = file(page, 'screen.png')
  await expect(screen.getByRole('combobox', { name: /^辨識服務/ })).toHaveCount(0)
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
  await tab(page, '附件與歷程')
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

test('接續草稿時沿用辨識結果，並可單獨刪除誤傳的附件', async ({ page }) => {
  await login(page, 'alice')
  await page.getByRole('link', { name: '新增報案' }).click()
  await page.getByLabel('操作描述').fill('合成誤傳附件')
  await page.getByLabel('選擇檔案').setInputFiles([
    { name: 'right.txt', mimeType: 'text/plain', buffer: text },
    { name: 'wrong.txt', mimeType: 'text/plain', buffer: Buffer.from('另一份內容\n') },
  ])
  for (const name of ['right.txt', 'wrong.txt'])
    await expect(file(page, name).getByText('可使用', { exact: true })).toBeVisible({ timeout: 15000 })
  const right = file(page, 'right.txt')
  await right.getByRole('button', { name: '讀取線索' }).click()
  await expect(right.getByLabel('錯誤碼（辨識）')).toHaveValue('E2048', { timeout: 15000 })
  await right.getByRole('button', { name: '再次辨識' }).or(right.getByRole('button', { name: '讀取線索' })).click()
  await expect(right.getByLabel('辨識紀錄').getByRole('option')).toHaveCount(2, { timeout: 15000 })

  await page.reload()
  let sent = 0
  page.on('request', request => { if (request.method() === 'POST' && request.url().endsWith('/recognitions')) sent++ })
  await page.getByText('合成誤傳附件').locator('..').getByRole('button', { name: '接續草稿' }).click()
  await expect(right.getByLabel('錯誤碼（辨識）')).toHaveValue('E2048')
  await right.getByRole('button', { name: '帶入錯誤碼' }).click()
  await expect(page.getByLabel('錯誤碼', { exact: true })).toHaveValue('E2048')
  expect(sent).toBe(0)

  page.once('dialog', dialog => dialog.dismiss())
  await page.getByRole('button', { name: '刪除 wrong.txt' }).click()
  await expect(file(page, 'wrong.txt')).toBeVisible()
  page.once('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: '刪除 wrong.txt' }).click()
  await expect(file(page, 'wrong.txt')).toHaveCount(0)
  await capture(page, 'removal')
  await page.getByRole('button', { name: '受理', exact: true }).click()
  await page.getByRole('heading', { name: /已受理/ }).getByRole('link').click()
  await tab(page, '附件與歷程')
  await expect(right).toBeVisible()
  await expect(file(page, 'wrong.txt')).toHaveCount(0)
  page.once('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: '刪除 right.txt' }).click()
  await expect(page.getByText('尚無附件。')).toBeVisible()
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

test('提案經審核後可搜尋，撤回後查無', async ({ page, browser }) => {
  const title = '合成閘道憑證輪替後送出失敗'
  await login(page, 'alice')
  await page.getByRole('link', { name: '案件中心' }).click()
  await page.getByRole('row').filter({ hasText: '合成閘道送出失敗' }).getByRole('link').click()
  await tab(page, '處理與回覆')
  await page.getByRole('button', { name: '提出案例' }).click()
  await expect(page.getByText('請勿填入個人資料，也不要貼上 AI 推測。')).toBeVisible()
  for (const name of ['標題', '症狀', '已確認原因', '解決方式'])
    await expect(page.getByLabel(name, { exact: true })).toHaveValue('')
  await page.getByLabel('標題', { exact: true }).fill(title)
  await page.getByLabel('症狀', { exact: true }).fill('送出後畫面停在處理中。')
  await page.getByLabel('已確認原因', { exact: true }).fill('閘道憑證輪替後未重新載入。')
  await page.getByLabel('解決方式', { exact: true }).fill('重新載入閘道憑證。')
  const submit = page.getByRole('button', { name: '送出審核' })
  await expect(submit).toBeDisabled()
  await page.getByLabel('其他團隊代碼').fill('missing')
  await submit.click()
  await expect(page.getByRole('alert').filter({ hasText: '找不到指定的團隊' })).toBeVisible()
  await expect(page.getByLabel('標題', { exact: true })).toHaveValue(title)
  await page.getByLabel('其他團隊代碼').fill('')
  await page.getByRole('checkbox', { name: '受理組' }).check()
  await capture(page, 'proposal')
  await submit.click()
  await page.getByRole('link', { name: '查看提案' }).click()
  await expect(page.getByRole('region', { name: '案例內容' })).toContainText('待審核')

  const bob = await (await browser.newContext()).newPage()
  await login(bob, 'bob')
  await bob.getByRole('link', { name: '知識庫' }).click()
  await expect(bob.getByText('歷史案例只供查證方向，不代表本案原因相同。').first()).toBeVisible()
  const search = async () => {
    await bob.getByLabel('搜尋症狀、錯誤碼或解法').fill('閘道憑證輪替')
    await bob.getByRole('button', { name: '搜尋', exact: true }).click()
  }
  await search()
  await expect(bob.getByText('沒有符合的案例')).toBeVisible()

  const rita = await (await browser.newContext()).newPage()
  await login(rita, 'rita')
  await rita.getByRole('link', { name: '知識庫' }).click()
  await rita.getByRole('link', { name: title }).click()
  await expect(rita.getByRole('heading', { name: title })).toBeFocused()
  const stale = await rita.context().newPage()
  await stale.goto(rita.url())
  await stale.getByLabel('理由（必填）').fill('內容仍須補充')
  await capture(rita, 'review')
  const approve = rita.getByRole('button', { name: '核准分享' })
  await rita.getByLabel('理由（必填）').fill('已核對原因與解法')
  await expect(approve).toBeDisabled()
  await rita.getByRole('checkbox', { name: '已確認去識別化' }).check()
  await approve.click()
  const article = rita.getByRole('region', { name: '案例內容' })
  await expect(article.getByText('已核准', { exact: true })).toBeVisible()
  await expect(rita.getByRole('link', { name: title })).toHaveCount(0)

  await stale.getByRole('button', { name: '駁回', exact: true }).click()
  await expect(stale.getByRole('status').filter({ hasText: '版本已變更，未送出內容已保留' })).toBeVisible()
  await expect(stale.getByLabel('理由（必填）')).toHaveValue('內容仍須補充')

  await search()
  await bob.getByRole('link', { name: title }).click()
  const found = bob.getByRole('region', { name: '案例內容' })
  await expect(found).toContainText('重新載入閘道憑證。')
  await expect(found).toContainText('歷史案例只供查證方向，不代表本案原因相同。')
  await expect(found).not.toContainText('已核對原因與解法')
  await expect(bob.getByRole('form', { name: '審核案例' })).toHaveCount(0)
  expect(bob.url()).not.toContain(encodeURIComponent('閘道'))
  await capture(bob, 'knowledge')

  await tab(page, '我的提案')
  await expect(page.getByRole('link', { name: title })).toContainText('審核理由　已核對原因與解法')

  await rita.getByLabel('理由（必填）').fill('解法已過時')
  rita.once('dialog', dialog => dialog.dismiss())
  await rita.getByRole('button', { name: '撤回案例' }).click()
  await expect(article.getByText('已核准', { exact: true })).toBeVisible()
  rita.once('dialog', dialog => dialog.accept())
  await rita.getByRole('button', { name: '撤回案例' }).click()
  await expect(article.getByText('已撤回', { exact: true })).toBeVisible()
  await search()
  await expect(bob.getByText('沒有符合的案例')).toBeVisible()
  await bob.reload()
  await expect(bob.getByRole('alert')).toContainText('資料不存在或已無權存取')
})

test('審核人員不能核准自己的提案，理由仍保留', async ({ page }) => {
  await login(page, 'rita')
  await page.getByRole('link', { name: '知識庫' }).click()
  await page.getByRole('link', { name: '合成自行提案' }).click()
  await page.getByLabel('理由（必填）').fill('自行核對')
  await page.getByRole('checkbox', { name: '已確認去識別化' }).check()
  await page.getByRole('button', { name: '核准分享' }).click()
  await expect(page.getByRole('alert')).toContainText('不能審核自己提出的案例')
  await expect(page.getByLabel('理由（必填）')).toHaveValue('自行核對')
  await expect(page.getByRole('region', { name: '案例內容' }).getByText('待審核', { exact: true })).toBeVisible()
})
