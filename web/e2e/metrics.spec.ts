import { expect, test } from '@playwright/test'
import { as, shots } from './support'

const tenant = 'TestMetricsWorkbench'
test.use({ actionTimeout: 10000 })

test('主管由統計回查明細，加總與統計一致並可前往案件', async ({ browser }) => {
  const page = await as(browser, tenant, 'alice')
  await page.getByRole('link', { name: '統計' }).click()
  const totals = page.getByRole('region', { name: '期間合計' })
  const tile = (name: string) => totals.getByRole('term').filter({ hasText: name }).locator('..')
  await expect(tile('案件')).toContainText('223 件')
  await expect(tile('首次回應按時率')).toContainText('99.5%')
  await expect(tile('首次回應按時率')).toContainText('221／222 件按時')
  await expect(tile('首次回應按時率')).toContainText('另有 1 件未到期')
  await expect(tile('處理按時率')).toContainText('50%')
  await expect(tile('處理按時率')).toContainText('1／2 件按時')
  await expect(tile('處理按時率')).toContainText('另有 221 件未到期')
  await expect(tile('平均處理時間')).toContainText('1 小時 30 分')
  await expect(tile('重開')).toContainText('1 次')

  const spans = page.getByRole('region', { name: '區間統計' }).getByRole('row')
  await expect(spans).toHaveCount(4)
  const details = page.getByRole('region', { name: '案件明細' })
  const cases = details.getByRole('row').filter({ has: page.getByRole('link') })
  await expect(cases).toHaveCount(50)
  for (let shown = 100; shown < 223; shown += 50) {
    await page.getByRole('button', { name: '載入更多' }).click()
    await expect(cases).toHaveCount(shown)
  }
  await page.getByRole('button', { name: '載入更多' }).click()
  await expect(cases).toHaveCount(223)
  await expect(page.getByText('已列出 223 件，共 223 件')).toBeVisible()
  await expect(page.getByRole('button', { name: '載入更多' })).toHaveCount(0)

  // Recount from the listed cases: first reply, resolution, reopened.
  const cells = await cases.evaluateAll(rows => rows.map(row => [...row.children].map(cell => cell.textContent!.trim())))
  const count = (column: number, value: string) => cells.filter(row => row[column] === value).length
  expect([count(4, '按時'), count(4, '逾期'), count(4, '未到期')]).toEqual([221, 1, 1])
  expect([count(5, '按時'), count(5, '逾期'), count(5, '未到期')]).toEqual([1, 1, 221])
  expect([count(6, '1 小時 30 分'), count(7, '1 次'), count(8, '1')]).toEqual([1, 1, 3])

  // One day holds more cases than a page and the site's day differs from the browser's.
  const busy = spans.filter({ hasText: '220' })
  await busy.getByRole('button', { name: /明細/ }).press('Enter')
  await expect(page.getByText('已列出 220 件，共 220 件')).toBeVisible()
  await expect(cases).toHaveCount(220)
  await expect(page.getByRole('heading', { name: /^案件明細/ })).toBeFocused()
  const late = spans.filter({ hasText: '0%（0／1）' })
  await expect(late).toContainText('尚無可計算的案件')
  await late.getByRole('button', { name: /明細/ }).click()
  await expect(cases).toHaveCount(1)
  await expect(cases).toContainText('逾期')

  const chart = page.getByRole('group', { name: /^按時率趨勢圖/ })
  await chart.focus()
  await page.keyboard.press('ArrowLeft')
  await expect(chart).toContainText(/首次回應/)
  await page.locator(':focus').blur()
  await shots(page, 'metrics')

  await cases.getByRole('link').click()
  await expect(page).toHaveURL(/\/cases\/[^/]+$/)
  await expect(page.getByRole('heading', { name: '合成統計案件 late' })).toBeVisible()
})

test('篩選期間、區間與團隊，沒有案件時說明尚無可計算', async ({ browser }) => {
  const page = await as(browser, tenant, 'alice')
  await page.goto('/statistics')
  const totals = page.getByRole('region', { name: '期間合計' })
  await expect(totals).toContainText('223 件')
  await page.getByRole('combobox', { name: '區間' }).selectOption('month')
  await page.getByRole('combobox', { name: '期間' }).selectOption('7')
  await page.getByRole('button', { name: '查詢', exact: true }).click()
  await expect(totals).toContainText('3 件')
  await expect(totals).not.toContainText('223 件')
  await page.getByRole('combobox', { name: '系統' }).selectOption('portal')
  await page.getByRole('button', { name: '查詢', exact: true }).click()
  await expect(totals.getByText('尚無可計算的案件')).toHaveCount(3)
  await expect(totals).not.toContainText('%')
  await page.getByRole('combobox', { name: '期間' }).selectOption('')
  await page.getByLabel('起始日期').fill('2024-01-01')
  await page.getByLabel('結束日期').fill('2025-12-31')
  await page.getByRole('button', { name: '查詢', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('不可超過 366 天')
})

test('管理員依對象查閱稽核，操作與結果都有說明', async ({ browser }) => {
  const page = await as(browser, tenant, 'admin')
  await expect(page.getByRole('link', { name: '統計' })).toHaveCount(0)
  await page.getByRole('link', { name: '稽核紀錄' }).click()
  const table = page.getByRole('region', { name: '稽核紀錄' })
  const row = table.getByRole('row').filter({ hasText: '更新案件處理' }).first()
  await expect(row).toContainText(tenant + '-alice')
  await expect(row).toContainText('成功')
  await expect(table.getByText('登入', { exact: true }).first()).toBeVisible()
  await expect(table).not.toContainText(/其他操作|其他結果|\/api\/v1/)
  await shots(page, 'audit')
  const id = await row.getByRole('cell').nth(2).textContent()
  await page.getByLabel('對象識別碼').fill(id!)
  await page.getByRole('button', { name: '查詢' }).click()
  // Claim, resolve, close, reopen and resolve again, plus two replies.
  await expect(table.getByRole('row').filter({ hasText: id! })).toHaveCount(7)
  await expect(table.getByRole('row')).toHaveCount(8)
  await page.getByLabel('結束時間').fill('2020-01-01T00:00')
  await page.getByRole('button', { name: '查詢' }).click()
  await expect(page.getByText('沒有符合條件的稽核紀錄')).toBeVisible()
})
