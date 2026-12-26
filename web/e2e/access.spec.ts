import { expect, test, type Page } from '@playwright/test'

async function login(page: Page, username: 'admin' | 'alex', password: string) {
  await page.getByLabel('租戶代碼').fill('west')
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
}

async function choose(page: Page, system: string, team: string) {
  await page.getByLabel('發生系統').selectOption({ label: system })
  await page.getByLabel('可分派團隊').selectOption({ label: team })
}

test('跨租戶切換、拒讀成員與停用後撤銷既有工作階段', async ({ page, browser, baseURL }) => {
  const password = process.env.DEMO_PASSWORD
  if (!baseURL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill('east')
  await page.getByRole('button', { name: '企業登入' }).click()
  await choose(page, '查詢系統', '工程一組')
  await expect(page).toHaveURL(new URL('/', baseURL).href)
  await expect(page.locator('header')).toContainText('east')
  await page.getByRole('button', { name: '更多功能' }).click()
  await page.getByRole('button', { name: '登出' }).click()

  await login(page, 'alex', password)
  await choose(page, '申請系統', '客服一組')
  await expect(page.locator('header')).toContainText('local-alex')
  await expect(page.locator('option').filter({ hasText: /查詢系統|工程一組/ })).toHaveCount(0)
  await expect(page.getByRole('link', { name: '成員管理' })).toHaveCount(0)
  await page.goto('/members')
  await expect(page.getByRole('alert')).toContainText('無權讀取')
  await expect(page.getByRole('table')).toHaveCount(0)
  expect((await page.request.get('/api/v1/members')).status()).toBe(403)
  await page.getByRole('link', { name: '返回工作台' }).click()
  await choose(page, '申請系統', '客服一組')

  const admin = await browser.newPage({ baseURL })
  try {
    await admin.goto('/')
    await login(admin, 'admin', password)
    await expect(admin.locator('header')).toContainText('supervisor')
    await admin.getByRole('link', { name: '成員管理' }).click()
    const alex = admin.getByRole('row').filter({ hasText: 'local-alex' })
    admin.once('dialog', dialog => dialog.accept())
    await alex.getByRole('button', { name: '停用' }).click()
    await expect(alex).toContainText('已停用')
    await page.bringToFront()
    // 無頭瀏覽器可能讓兩個 context 同時保持焦點。
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(page.getByRole('heading', { name: '登入工作台' })).toBeVisible()
    await expect(page.getByRole('alert')).toContainText('登入已失效')
    await expect(page.locator('body')).not.toContainText(/local-alex|申請系統|客服一組/)
  } finally {
    await admin.close()
  }
})
