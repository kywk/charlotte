import { expect, test, type Page, type Route } from '@playwright/test'
import { login, tab } from './support'

test.describe.configure({ mode: 'parallel' })
const tenant = 'TestRecoveryWorkbench'
const down = (route: Route) => route.fulfill({ status: 503, json: { code: 'unavailable' } })
const navigate = (page: Page, name: string) =>
  page.getByRole('navigation', { name: '主要導覽' }).getByRole('link', { name, exact: true }).click()

const screens: [user: string, link: string, api: string, again: RegExp][] = [
  ['alice', '案件中心', 'cases', /重新載入/],
  ['alice', '系統異常', 'incidents', /重新載入/],
  ['alice', '知識庫', 'knowledge', /重新載入/],
  ['alice', '統計', 'metrics', /查詢/],
  ['alice', '站點設定', 'settings', /重新載入/],
  ['admin', '成員管理', 'members', /重新載入/],
  ['admin', '分析管道', 'settings', /重新載入/],
  ['admin', '日誌來源管理', 'log-sources', /重新載入/],
  ['admin', '投遞紀錄', 'deliveries', /查詢|重新載入/],
  ['admin', '稽核紀錄', 'audit', /查詢/],
]

for (const user of ['alice', 'admin']) {
  test(`服務中斷時各畫面說明原因並可重試（${user}）`, async ({ page }) => {
    await login(page, tenant, user)
    for (const [, link, api, again] of screens.filter(screen => screen[0] === user)) {
      // Leave first, so that opening the screen reads it anew.
      // The workbench and the case list share one view, which would not read again.
      await navigate(page, link === '案件中心' ? '知識庫' : '工作台')
      const pattern = new RegExp(`/api/v1/${api}([/?]|$)`)
      await page.route(pattern, down)
      await navigate(page, link)
      const alert = page.getByRole('main').getByRole('alert').filter({ hasText: '服務暫時無法使用' })
      await expect(alert.first(), link).toBeVisible()
      await page.unroute(pattern)
      await page.getByRole('main').getByRole('button', { name: again }).first().click()
      await expect(alert, link).toHaveCount(0)
    }
  })
}

test('通知與草稿中斷後可重新讀取', async ({ page }) => {
  await login(page, tenant, 'bob')
  await page.route(/\/api\/v1\/(notifications|drafts)/, down)
  await page.getByRole('link', { name: /^通知/ }).click()
  await expect(page.getByRole('alert')).toContainText('服務暫時無法使用')
  await navigate(page, '新增報案')
  // The notices stay on screen until the next page has loaded.
  await expect(page.getByRole('heading', { name: '新增報案', exact: true })).toBeVisible()
  await expect(page.getByRole('alert')).toContainText('服務暫時無法使用')
  await page.unroute(/\/api\/v1\/(notifications|drafts)/)
  await page.getByRole('button', { name: '重新載入' }).click()
  await expect(page.getByText('尚無草稿')).toBeVisible()
})

test('斷線時保留輸入，恢復後只受理一次', async ({ page, context }) => {
  await login(page, tenant, 'alice')
  await navigate(page, '新增報案')
  const description = page.getByLabel('操作描述')
  await description.fill('斷線中的合成報案')
  await context.setOffline(true)
  await expect(page.getByRole('alert').filter({ hasText: '目前離線' })).toBeVisible()
  await page.getByRole('button', { name: '受理', exact: true }).click()
  await expect(page.getByRole('alert').filter({ hasText: '無法連線到伺服器' })).toContainText('以相同內容重試')
  await expect(description).toHaveValue('斷線中的合成報案')
  await context.setOffline(false)
  await expect(page.getByRole('alert').filter({ hasText: '目前離線' })).toHaveCount(0)

  // The answer is lost after the server accepted the case.
  let lost = true
  await page.route('**/api/v1/cases', async route => {
    if (route.request().method() !== 'POST' || !lost) return route.continue()
    lost = false
    await route.fetch()
    return route.abort()
  })
  await page.getByRole('button', { name: '受理', exact: true }).click()
  await expect(description).toHaveValue('斷線中的合成報案')
  await page.getByRole('button', { name: '受理', exact: true }).click()
  await expect(page.getByRole('heading', { name: /已受理/ })).toBeVisible()
  const list = await (await page.request.get('/api/v1/cases?q=' + encodeURIComponent('斷線中的合成報案'))).json()
  expect(list.items).toHaveLength(1)
})

test('逾時、版本衝突與無法確認登入時不丟失回覆', async ({ page }) => {
  test.setTimeout(60000)
  await login(page, tenant, 'alice')
  await page.getByRole('row').filter({ hasText: '合成回覆案件' }).getByRole('link').click()
  const reply = page.getByLabel('實際回覆內容')
  await tab(page, '處理與回覆')
  await reply.fill('尚未送出的合成回覆')
  await page.getByRole('button', { name: '帶入目前時間' }).click()
  await page.getByLabel('已實際聯絡並確認回覆內容').check()

  // A failed session check must not sign the person out.
  await page.route('**/api/v1/me', down)
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(page.getByRole('alert').filter({ hasText: '暫時無法確認登入狀態' })).toBeVisible()
  await expect(reply).toHaveValue('尚未送出的合成回覆')
  await page.unroute('**/api/v1/me')
  await page.getByRole('button', { name: '再次確認' }).click()
  await expect(page.getByRole('alert').filter({ hasText: '暫時無法確認登入狀態' })).toHaveCount(0)

  // No answer at all until the request times out.
  await page.route('**/replies', () => {})
  await page.getByRole('button', { name: '記錄回覆' }).click()
  await expect(page.getByRole('alert').filter({ hasText: '等候回應逾時' })).toContainText('重試', { timeout: 20000 })
  await expect(reply).toHaveValue('尚未送出的合成回覆')
  await page.unroute('**/replies')

  // Someone else changes the case first.
  const path = '/api/v1/cases/' + page.url().split('/').pop()
  const current = await page.request.get(path)
  const changed = await page.request.post(path + '/actions', {
    headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': 'elsewhere', 'If-Match': current.headers()['etag']! },
    data: { action: 'claim' },
  })
  expect(changed.status()).toBe(200)
  await page.getByRole('button', { name: '記錄回覆' }).click()
  await expect(page.getByRole('status').filter({ hasText: '版本已變更' })).toContainText('未送出內容已保留')
  await expect(reply).toHaveValue('尚未送出的合成回覆')
  // The case changed, so the person confirms the reply once more.
  const confirmed = page.getByLabel('已實際聯絡並確認回覆內容')
  await expect(confirmed).not.toBeChecked()
  await confirmed.check()
  await page.getByRole('button', { name: '記錄回覆' }).click()
  await expect(page.getByRole('status').filter({ hasText: '已儲存' })).toBeVisible()
})

test('撤權後清除案件內容', async ({ page }) => {
  await login(page, tenant, 'bob')
  await page.getByRole('row').filter({ hasText: '合成回覆案件' }).getByRole('link').click()
  await expect(page.getByRole('heading', { name: '合成回覆案件' })).toBeVisible()
  await page.route(/\/api\/v1\/cases\//, route => route.fulfill({ status: 403, json: { code: 'forbidden' } }))
  await page.getByRole('button', { name: '重新載入', exact: true }).click()
  await expect(page.getByRole('main').getByRole('alert')).toContainText('資料不存在或已無權存取')
  await expect(page.getByText('合成回覆案件')).toHaveCount(0)
  await expect(page.getByRole('link', { name: '返回工作台' })).toBeVisible()
  // The refusal has the session checked too. A second check is skipped until that ends.
  await expect(page.getByRole('button', { name: '重新驗證' })).toHaveAttribute('aria-busy', 'false')

  await page.route('**/api/v1/me', route => route.fulfill({ status: 401, json: { code: 'unauthenticated' } }))
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(page.getByRole('alert')).toContainText('登入已失效或帳號已停用，請重新登入')
  await expect(page.getByLabel('租戶代碼')).toBeVisible()
})

test('按下登出後立刻離開頁面，工作階段仍會失效', async ({ page }) => {
  await login(page, tenant, 'alice')
  await page.getByRole('button', { name: '更多功能' }).click()
  // The page unloads in the same task that sends the request.
  await page.evaluate(() => {
    const button = [...document.querySelectorAll('button')].find(item => item.textContent?.trim() === '登出')!
    button.click()
    location.href = 'about:blank'
  })
  await page.waitForURL('about:blank')
  await expect.poll(async () => (await page.request.get('/api/v1/me')).status()).toBe(401)
})
