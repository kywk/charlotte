import { expect, test, type Page } from '@playwright/test'

async function login(page: Page, username: 'alice' | 'dev', password: string) {
  await page.getByLabel('租戶代碼').fill('TestBatch2Workbench')
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
}

test('客服接續草稿受理並認領，工程主管從原案登記及關聯異常', async ({ page }) => {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  const description = `送出合成申請後畫面逾時 ${Date.now()}`
  await page.goto('/')
  await login(page, 'alice', password)
  await page.getByRole('link', { name: '新增報案' }).click()
  await page.getByLabel('操作描述').fill(description)
  await page.getByRole('button', { name: '儲存草稿' }).click()
  await expect(page.getByRole('status')).toContainText('草稿已儲存')
  await page.reload()
  await page.getByText(description).locator('..').getByRole('button', { name: '接續草稿' }).click()
  await expect(page.getByLabel('操作描述')).toHaveValue(description)
  await page.getByRole('button', { name: '受理', exact: true }).click()
  const number = await page.getByRole('heading', { name: /已受理/ }).getByRole('link').innerText()

  await page.getByRole('link', { name: '案件中心' }).click()
  const row = page.getByRole('row').filter({ hasText: description })
  await row.getByRole('button', { name: '認領' }).click()
  await expect(row.getByRole('cell', { name: '處理中', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '更多功能' }).click()
  await page.getByRole('button', { name: '登出' }).click()

  await login(page, 'dev', password)
  await page.getByRole('table').getByRole('link', { name: number, exact: true }).click()
  await page.getByRole('link', { name: '選擇異常以關聯本案' }).click()
  const title = `合成申請服務逾時 ${number}`
  await page.getByLabel('異常標題').fill(title)
  await page.getByRole('button', { name: '登記異常' }).click()
  await page.getByLabel('關聯原因').fill('同一時段送出申請均逾時')
  await page.getByRole('button', { name: '確認關聯 1 件' }).click()
  const linked = page.locator('section').filter({ has: page.getByRole('heading', { name: /關聯案件/ }) })
  await linked.getByRole('link').click()
  await expect(page.getByRole('heading', { name: description })).toBeVisible()
  await expect(page.getByRole('article').getByRole('link', { name: title })).toBeVisible()
})
