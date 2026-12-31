import { expect, test } from '@playwright/test'
import { tab } from './support'

test('從跨服務事件核對事發版本、例外轉換與程式位置', async ({ page }) => {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill('TestVersionEvidence')
  await page.getByLabel('帳號', { exact: true }).fill('dev')
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
  await page.getByRole('link', { name: '案件中心' }).click()
  await page.getByRole('row').filter({ hasText: '事發版本驗收' }).getByRole('link').click()
  await tab(page, '調查與證據')
  const commit = (digit: string) => page.getByText('Commit　' + digit.repeat(40), { exact: true })
  await expect(commit('1')).toBeVisible({ timeout: 15000 })
  await page.getByRole('button', { name: /^core ·/ }).click()
  await expect(commit('3')).toBeVisible()
  await expect(commit('1')).toHaveCount(0)
  await expect(page.getByText(/WidgetController.java:\d+ .*searchWidgets/).first()).toBeVisible()
  await expect(page.getByText(/IllegalArgumentException.*E-17/).first()).toBeVisible()
  await page.getByText('快照參照與摘要').first().click()
  await expect(page.getByText(/^sha256:[a-f0-9]{64}$/).first()).toBeVisible()
})
