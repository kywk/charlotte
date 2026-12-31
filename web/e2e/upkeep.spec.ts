import { expect, test } from '@playwright/test'
import { as, shots, tab } from './support'

const tenant = 'TestUpkeepWorkbench'
test.use({ actionTimeout: 10000 })

test('在任何頁面以追蹤碼或系統找到案件、異常與案例', async ({ browser }) => {
  const page = await as(browser, tenant, 'alice')
  await page.getByRole('link', { name: '通知' }).click()
  const box = page.getByRole('searchbox', { name: '全域搜尋' })
  await box.fill('ab12cd34ef567890')
  await box.press('Enter')
  await expect(page.getByRole('heading', { name: '搜尋「ab12cd34ef567890」' })).toBeVisible()
  const cases = page.getByRole('region', { name: /^案件/ })
  await expect(cases.getByRole('listitem')).toHaveCount(1)
  await expect(cases).toContainText('合成閘道逾時')
  await expect(page.getByText('沒有符合的系統異常。')).toBeVisible()
  // The words may name a person, so they stay out of the browsing history.
  expect(page.url()).toMatch(/\/search$/)

  await box.fill('閘道')
  await page.getByRole('button', { name: '開始全域搜尋' }).click()
  await expect(cases.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('region', { name: /^系統異常/ }).getByRole('link')).toHaveText('合成閘道中斷')
  await expect(page.getByRole('region', { name: /^歷史案例/ }).getByRole('link')).toHaveText('合成閘道案例')
  await shots(page, 'search')
  await box.fill('申請系統')
  await box.press('Enter')
  await expect(cases.getByRole('listitem')).toHaveCount(1)
  await cases.getByRole('link').click()
  await expect(page.getByRole('heading', { name: '合成閘道逾時' })).toBeVisible()

  const eve = await as(browser, tenant, 'eve')
  await eve.getByRole('searchbox', { name: '全域搜尋' }).fill('閘道')
  await eve.getByRole('button', { name: '開始全域搜尋' }).click()
  await expect(eve.getByText('沒有符合的案件。')).toBeVisible()
  await expect(eve.getByText('沒有符合的系統異常。')).toBeVisible()
  await expect(eve.getByText('沒有符合的案例。')).toBeVisible()
  const admin = await as(browser, tenant, 'admin')
  await expect(admin.getByRole('searchbox', { name: '全域搜尋' })).toHaveCount(0)
})

test('主管收緊狀態轉移後，承辦人依規則操作', async ({ browser }) => {
  const page = await as(browser, tenant, 'alice')
  await page.goto('/settings')
  await tab(page, '狀態轉移')
  const rules = page.getByRole('region', { name: '案件狀態轉移' })
  await expect(rules.getByRole('row')).toHaveCount(14)
  await expect(rules.getByRole('checkbox', { name: '新報案 → 處理中，客服', exact: true })).toBeChecked()
  await rules.getByRole('checkbox', { name: '新報案 → 待補資料，客服', exact: true }).uncheck()
  await rules.getByRole('checkbox', { name: '新報案 → 處理中，須填理由' }).check()
  await shots(page, 'transitions')
  const sent = page.waitForRequest(request => request.method() === 'PATCH')
  await page.getByRole('button', { name: '儲存變更' }).click()
  expect((await sent).postDataJSON()).toEqual({ transitions: [
    { from: 'new', to: 'working', roles: ['support', 'support_lead', 'engineer', 'engineering_lead', 'reviewer', 'admin'], reasonRequired: true },
    { from: 'new', to: 'waiting', roles: ['support_lead', 'engineer', 'engineering_lead', 'reviewer', 'admin'], reasonRequired: false },
  ] })
  await expect(page.getByRole('status').filter({ hasText: '已儲存' })).toBeVisible()
  await page.reload()
  await tab(page, '狀態轉移')
  await expect(rules.getByRole('checkbox', { name: '新報案 → 待補資料，客服', exact: true })).not.toBeChecked()

  const bob = await as(browser, tenant, 'bob')
  await bob.goto('/cases')
  await bob.getByRole('button', { name: '認領', exact: true }).click()
  await expect(bob.getByRole('alert')).toContainText('站點規定認領須填理由')
  await bob.getByRole('link', { name: /^CS-/ }).click()
  await expect(bob.getByRole('heading', { name: '合成閘道逾時' })).toBeVisible()
  await tab(bob, '處理與回覆')
  await expect(bob.getByRole('option', { name: '認領' })).toHaveCount(1)
  await expect(bob.getByRole('option', { name: '要求補件' })).toHaveCount(0)
})
