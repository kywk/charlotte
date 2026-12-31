import { expect, test, type Page } from '@playwright/test'
import { tab } from './support'

async function openCase(page: Page, username: 'alice' | 'dev') {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill('TestAnalysisProjection')
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
  await page.getByRole('link', { name: '案件中心' }).click()
  await page.getByRole('row').filter({ hasText: '送出申請時失敗' }).getByRole('link').click()
  await expect(page.getByText('AI 分析　已完成')).toBeVisible()
}

test('客服帶入草稿時保留已輸入內容且仍須自行確認', async ({ page }) => {
  await openCase(page, 'alice')
  await expect(page.getByRole('heading', { name: '初步研判', exact: true })).toBeVisible()
  await tab(page, '調查與證據')
  await expect(page.getByRole('region', { name: '分析結果' })).toHaveCount(0)
  await tab(page, '處理與回覆')
  const body = page.getByLabel('實際回覆內容')
  const fill = page.getByRole('button', { name: '帶入建議回覆' })
  await expect(body).toHaveValue('')
  await body.fill('已電話說明受理')
  await expect(fill).toBeDisabled()
  await body.fill('')
  await fill.click()
  await expect(body).toHaveValue('我們正在確認申請結果。')
  await expect(page.getByRole('checkbox', { name: '已實際聯絡並確認回覆內容' })).not.toBeChecked()
  await expect(page.getByRole('button', { name: '記錄回覆' })).toBeDisabled()
})

test('工程師由假設的引用跳到事件與程式位置', async ({ page }) => {
  await openCase(page, 'dev')
  await tab(page, '調查與證據')
  const result = page.getByRole('region', { name: '分析結果' })
  await expect(result.getByText('信心　中')).toBeVisible()
  await expect(result.getByText('反對證據　尚未提供')).toBeVisible()
  await expect(result.getByText('合成缺口')).toBeVisible()
  await result.getByRole('button', { name: /^程式位置 ·/ }).click()
  await expect(page.locator(':focus')).toContainText('src/secret.go:7')
  await result.getByRole('button', { name: /^事件 ·/ }).first().click()
  await expect(page.locator(':focus')).toContainText('事件證據')
})
