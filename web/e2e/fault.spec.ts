import { expect, test } from '@playwright/test'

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
      await expect(panel.getByText('驗證')).toBeVisible()
      await expect(panel).not.toContainText('POST')
      return
    }
    await expect(panel.getByText(/傳播/).first()).toBeVisible()
    await panel.getByText('展開所有嘗試').click()
    await expect(panel.getByText(/成功/)).toBeVisible()
    await page.setViewportSize({ width: 390, height: 800 })
    await panel.getByText('清單', { exact: true }).press('Enter')
    await panel.getByRole('button', { name: /b · 轉傳/ }).press('Enter')
    await expect(panel.locator('aside')).toContainText('b:POST /apply')
    await expect(panel.locator('summary').first()).toBeVisible()
  })
}
