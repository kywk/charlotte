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
  await page.getByText('確認通知值班人員').click()
  await expect(page.getByText(/已送出，尚無已讀回條/)).toBeVisible({timeout:12000})
  await page.context().clearCookies()
  await open('dev')
  await page.getByText('認領通報', { exact: true }).click()
  await expect(page.getByText(/desk · 已認領/)).toBeVisible()
})
