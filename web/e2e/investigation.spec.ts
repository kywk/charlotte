import { expect, test, type Page } from '@playwright/test'
import { tab } from './support'

async function login(page: Page, username: 'alice' | 'dev' | 'admin') {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill('TestInvestigationWorkbench')
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
}

for (const role of ['alice', 'dev'] as const) {
  test(`${role === 'alice' ? '客服' : '工程'}確認候選後重讀原案`, async ({ page }) => {
    await login(page, role)
    const description = `合成申請送出失敗 ${role}`
    await page.getByRole('link', { name: '案件中心' }).click()
    await page.getByRole('row').filter({ hasText: description }).getByRole('link').click()
    await expect(page.getByRole('heading', { name: description })).toBeVisible()
    const original = page.url()
    await tab(page, '調查與證據')
    const candidates = page.getByRole('list', { name: '調查候選' })
    await expect(page.getByText('入口搜尋 · 完整', { exact: true })).toBeVisible({ timeout: 15000 })
    await expect(candidates.getByRole('listitem')).toHaveCount(2)
    const choice = page.getByRole('combobox', { name: '候選操作' })
    const id = await choice.getByRole('option', { name: /相差 0 秒/ }).getAttribute('value')
    if (!id) throw new Error('找不到符合事發時間的候選')
    await choice.selectOption(id)
    await page.getByLabel('確認原因').fill('已核對送出時間與第一筆操作相符')
    await page.getByRole('button', { name: '確認候選', exact: true }).click()
    const revision = page.getByRole('heading', { name: '調查進度 · 第 2 版' })
    await expect(revision).toBeVisible()
    await page.reload()
    await expect(page).toHaveURL(original)
    await tab(page, '調查與證據')
    await expect(page.getByRole('heading', { name: description })).toBeVisible()
    await expect(revision).toBeVisible()
    await expect(page.getByText('下游查證 · 完整', { exact: true })).toBeVisible({ timeout: 15000 })
    await expect(candidates.getByRole('listitem').filter({ hasText: '已確認' })).toContainText('相差 0 秒')
    const timeline = page.getByRole('heading', { name: '事件時間線' })
    if (role === 'alice') {
      await expect(timeline).toHaveCount(0)
      await expect(page.getByText(/查詢時間窗|文件 doc-/)).toHaveCount(0)
      return
    }

    await expect(timeline).toBeVisible()
    await page.getByRole('button', { name: /^core ·/ }).click()
    await expect(page.getByLabel('篩選服務')).toHaveValue('core')
    await expect(page.getByRole('listitem').getByRole('button', { name: /· core ·/ })).toBeVisible()
    await expect(page.getByText('索引 core · 文件 doc-core')).toBeVisible()
  })
}

test('管理員讀取已啟用的入口並測試連線', async ({ page }) => {
  await login(page, 'admin')
  await page.getByRole('link', { name: '日誌來源管理' }).click()
  await expect(page).toHaveURL(/\/log-sources$/)
  const row = page.getByRole('row').filter({ hasText: 'edge-a' })
  await expect(row).toContainText('已啟用')
  await row.getByRole('button', { name: '測試連線' }).click()
  await expect(page.getByRole('status')).toContainText('「edge-a」連線測試成功')
})
