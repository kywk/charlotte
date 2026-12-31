import { expect, test, type Page } from '@playwright/test'
import { login } from './support'

test.describe.configure({ mode: 'parallel' })
const tenant = 'TestPreferencesWorkbench'

async function openCases(page: Page) {
  await page.getByRole('navigation', { name: '主要導覽' }).getByRole('link', { name: '案件中心' }).click()
  await page.getByText('儲存的篩選與顯示欄位').click()
}
const header = (page: Page, name: string) => page.getByRole('columnheader', { name })
const dark = (page: Page) => page.locator('html.dark')
const priority = (page: Page) => page.getByRole('combobox', { name: '優先級', exact: true })

test('主題、欄位與篩選在重新登入後套用，換人不沿用', async ({ page }) => {
  await login(page, tenant, 'alice')
  const theme = page.getByLabel('主題')
  await expect(theme).toHaveValue('system')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(dark(page)).toHaveCount(1)
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(dark(page)).toHaveCount(0)
  await openCases(page)
  await theme.selectOption('dark')
  await expect(dark(page)).toHaveCount(1)

  const due = page.getByRole('checkbox', { name: '期限' })
  await due.uncheck()
  await expect(header(page, '期限')).toHaveCount(0)
  await expect(page.getByRole('checkbox', { name: '案號' })).toBeDisabled()
  await expect(page.getByRole('checkbox', { name: '摘要' })).toBeDisabled()

  // Saved with the keyboard alone, and the search text stays out.
  await page.getByRole('searchbox', { name: '搜尋案件' }).fill('CS-000001')
  await priority(page).selectOption('P2')
  await page.getByText('更多篩選條件').click()
  await page.getByLabel('受理起日').fill('2026-01-02T03:04')
  const sent: string[] = []
  page.on('request', request => { if (request.method() === 'PUT') sent.push(request.postData()!) })
  await page.getByLabel('篩選名稱').fill('合成檢視')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('status').filter({ hasText: '已儲存「合成檢視」。搜尋文字不會儲存。' })).toBeVisible()
  expect(sent.join()).not.toContain('CS-000001')
  await page.getByRole('button', { name: '設為預設' }).press('Enter')
  await expect(page.getByLabel('儲存的篩選')).toContainText('合成檢視（預設）')

  await page.getByRole('button', { name: '更多功能' }).click()
  await page.getByRole('button', { name: '登出' }).click()
  await expect(theme).toHaveValue('system')
  await expect(dark(page)).toHaveCount(0)
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage, location.href]))).not.toContain('合成檢視')

  await login(page, tenant, 'bob')
  await openCases(page)
  await expect(theme).toHaveValue('system')
  await expect(header(page, '期限')).toBeVisible()
  await expect(priority(page)).toHaveValue('')
  await expect(page.getByLabel('儲存的篩選')).toContainText('尚無儲存的篩選')
  await page.getByRole('button', { name: '更多功能' }).click()
  await page.getByRole('button', { name: '登出' }).click()
  await expect(page.getByRole('button', { name: '本機登入' })).toBeVisible()

  const query = page.waitForRequest(request => request.url().includes('/api/v1/cases?') && request.url().includes('priority=P2'))
  await login(page, tenant, 'alice')
  await expect(theme).toHaveValue('dark')
  await expect(dark(page)).toHaveCount(1)
  await openCases(page)
  await query
  await expect(priority(page)).toHaveValue('P2')
  await expect(page.getByLabel('受理起日')).toHaveValue('2026-01-02T03:04')
  await expect(page.getByRole('searchbox', { name: '搜尋案件' })).toHaveValue('')
  await expect(header(page, '期限')).toHaveCount(0)

  const picked = page.getByLabel('儲存的篩選')
  await picked.selectOption('合成檢視')
  await page.locator('#case-filters').getByRole('button', { name: '清除篩選' }).click()
  await expect(priority(page)).toHaveValue('')
  await page.getByRole('button', { name: '套用' }).click()
  await expect(priority(page)).toHaveValue('P2')
  await page.getByLabel('篩選名稱').fill('改名後')
  await page.getByRole('button', { name: '改名' }).click()
  await expect(picked).toContainText('改名後（預設）')
  await expect(picked).not.toContainText('合成檢視')
  page.once('dialog', dialog => dialog.accept())
  await page.getByRole('button', { name: '刪除' }).click()
  await expect(picked).toContainText('尚無儲存的篩選')
})

test('偏好衝突時保留輸入，重試後兩邊的變更都在', async ({ page }) => {
  await login(page, tenant, 'dev')
  await openCases(page)
  await expect(page.getByLabel('篩選名稱')).toBeVisible()
  // Another device saves first.
  const other = await page.request.put('/api/v1/me/preferences', {
    headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': 'other-device', 'If-Match': '"0"' },
    data: { theme: 'light', columns: ['number', 'summary'], views: [{ name: '他處', default: false, filters: {} }] },
  })
  expect(other.status()).toBe(200)
  const name = page.getByLabel('篩選名稱')
  await name.fill('本機')
  await page.getByRole('button', { name: '儲存目前條件' }).click()
  await expect(page.getByRole('alert')).toContainText('偏好已在其他地方更新')
  await expect(name).toHaveValue('本機')
  await expect(page.getByLabel('儲存的篩選')).toContainText('他處')
  await page.getByRole('button', { name: '重試' }).click()
  await expect(page.getByLabel('儲存的篩選')).toContainText('本機')
  await expect(page.getByLabel('儲存的篩選')).toContainText('他處')
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('偏好讀取失敗不擋住工作，寫入中斷後以同一操作鍵重試', async ({ page }) => {
  let down = true
  let lost = false
  const keys: string[] = []
  // The alert disappears when a retry starts, before its response arrives.
  async function savedTheme(theme: string) {
    const response = await page.waitForResponse(r => r.url().endsWith('/api/v1/me/preferences') &&
      r.request().method() === 'PUT' && r.request().postDataJSON().theme === theme)
    expect(response.status()).toBe(200)
    expect((await response.json()).theme).toBe(theme)
  }
  await page.route('**/api/v1/me/preferences', async route => {
    if (down) return route.fulfill({ status: 503, json: { code: 'unavailable' } })
    if (route.request().method() !== 'PUT') return route.continue()
    keys.push(route.request().headers()['idempotency-key']!)
    // The first write reaches the server but its answer is lost.
    if (keys.length === 1 && !lost) { lost = true; await route.fetch(); return route.abort() }
    return route.continue()
  })
  await login(page, tenant, 'admin')
  await expect(page.getByRole('alert')).toContainText('無法讀取個人偏好')
  await expect(page.getByRole('navigation', { name: '主要導覽' }).getByRole('link', { name: '成員管理' })).toBeVisible()
  // Chosen before anything could be read: kept, and saved by the retry.
  await page.getByLabel('主題').selectOption('light')
  down = false
  await page.getByRole('button', { name: '重試' }).click()
  await expect.poll(() => keys.length).toBe(1)
  await expect(page.getByRole('alert')).toContainText('偏好未能儲存')
  await Promise.all([savedTheme('light'), page.getByRole('button', { name: '重試' }).click()])
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByLabel('主題')).toHaveValue('light')
  expect(keys[1]).toBe(keys[0])
  await Promise.all([savedTheme('dark'), page.getByLabel('主題').selectOption('dark')])
  expect(keys).toHaveLength(3)
  expect(keys[2]).not.toBe(keys[1])
  await page.reload()
  await expect(page.getByLabel('主題')).toHaveValue('dark')
})

test('清單不等失敗的偏好讀取', async ({ page }) => {
  // Never answers.
  await page.route('**/api/v1/me/preferences', () => {})
  await login(page, tenant, 'eve')
  await page.getByRole('navigation', { name: '主要導覽' }).getByRole('link', { name: '案件中心' }).click()
  await expect(page.getByText('沒有符合條件的案件')).toBeVisible()
})
