import { expect, test } from '@playwright/test'
import { tab } from './support'

for (const user of ['dev', 'alice']) {
  test('故障定位與角色投影 ' + user, async ({ page }) => {
    await page.goto('/')
    await page.getByLabel('租戶代碼').fill('TestFaultGraphC44')
    await page.getByLabel('帳號', { exact: true }).fill(user)
    await page.getByLabel('密碼', { exact: true }).fill(process.env.DEMO_PASSWORD!)
    await page.getByRole('button', { name: '本機登入' }).click()
    await page.getByRole('link', { name: '案件中心' }).click()
    await page.getByRole('row').filter({ hasText: '合成故障定位' }).getByRole('link').click()
    const panel = page.getByRole('region', { name: '故障定位' })
    await expect(panel.getByText(/高信心/).first()).toBeVisible()
    if (user === 'alice') {
      await expect(panel.getByRole('list', { name: '呼叫順序' }).getByRole('listitem')).toHaveText([
        '受理回報失敗', '→申請轉傳錯誤', '→驗證回傳錯誤',
      ])
      await expect(panel).toContainText('受理呼叫申請，申請呼叫驗證。驗證回傳錯誤，根因待查。')
      await page.evaluate(() => {
        let value = ''
        Object.defineProperty(navigator, 'clipboard', { value: {
          writeText: async (text: string) => { value = text }, readText: async () => value,
        } })
      })
      await expect(panel).not.toContainText('含 AI 建議')
      await panel.getByRole('button', { name: '複製聯絡說明' }).click()
      await expect(panel.getByRole('status')).toContainText('已複製')
      const text = await page.evaluate(() => navigator.clipboard.readText())
      expect(text).toContain('受理呼叫申請，申請呼叫驗證')
      await page.getByRole('button', { name: '帶入聯絡說明' }).click()
      await expect(page.getByLabel('通報理由')).toHaveValue(text)
      await expect(page.getByRole('button', { name: '帶入聯絡說明' })).toBeDisabled()
      await page.setViewportSize({ width: 390, height: 800 })
      await expect(panel.getByRole('list')).toBeVisible()
      await expect(panel).not.toContainText('POST')

      // Keep the real fault graph and duty preview, supplying only a synthetic AI assessment.
      const step = '請核對驗證規則並回報是否入件。'
      await page.route('**/investigations/*', async route => {
        const response = await route.fetch(), run = await response.json()
        run.assessment = { preliminary: true, aiAssisted: true, summary: '驗證異常待查', nextSteps: [step] }
        await route.fulfill({ response, json: run })
      })
      await page.reload()
      await expect(panel).toContainText('含 AI 建議')
      await page.getByRole('button', { name: '帶入聯絡說明' }).click()
      await expect(page.getByLabel('通報理由')).toHaveValue(new RegExp(step + '$'))
      return
    }
    await expect(panel.getByRole('button', { name: '複製聯絡說明' })).toHaveCount(0)
    await expect(panel.getByText(/傳播/).first()).toBeVisible()
    await panel.getByText('展開所有嘗試').click()
    await expect(panel.getByText(/成功/)).toBeVisible()
    await panel.getByText('3D', { exact: true }).click()
    await expect(panel.getByLabel('三維呼叫圖').getByRole('button')).toHaveCount(4)
    await expect(panel.getByLabel('三維呼叫圖').getByRole('button', { pressed:true })).toContainText('c ·')
    await panel.getByLabel('旋轉').press('ArrowRight')
    await page.setViewportSize({ width: 390, height: 800 })
    await panel.getByText('清單', { exact: true }).press('Enter')
    await panel.getByRole('button', { name: /b · 轉傳/ }).press('Enter')
    await expect(panel.locator('aside')).toContainText('b:POST /apply')
    await expect(panel.locator('summary').first()).toBeVisible()
  })
}

test('客服直接通知，工程師認領', async ({ page }) => {
  async function open(user: string) {
    await page.goto('/')
    await page.getByLabel('租戶代碼').fill('TestFaultGraphC44')
    await page.getByLabel('帳號', { exact: true }).fill(user)
    await page.getByLabel('密碼', { exact: true }).fill(process.env.DEMO_PASSWORD!)
    await page.getByRole('button', { name: '本機登入' }).click()
    await page.getByRole('link', { name: '案件中心' }).click()
    await page.getByRole('row').filter({ hasText: '合成故障定位' }).getByRole('link').click()
  }
  await open('alice')
  await page.getByLabel('通報理由').fill('已核對驗證失敗')
  const action = page.locator('section').filter({ has: page.getByRole('heading', { name: '案件操作' }) })
  await tab(page, '處理與回覆')
  await action.getByRole('combobox').first().selectOption('claim')
  await action.getByRole('button', { name: '確認操作' }).click()
  await expect(page.locator('.case-meta')).toContainText('處理中')
  await expect(page.getByLabel('通報理由')).toHaveValue('已核對驗證失敗')
  await page.getByText('確認通知值班人員').click()
  await expect(page.getByText(/已送出，尚無已讀回條/)).toBeVisible({timeout:12000})
  await page.context().clearCookies()
  await open('dev')
  await page.getByText('認領通報', { exact: true }).click()
  await expect(page.getByText(/desk · 已認領/)).toBeVisible()
})
