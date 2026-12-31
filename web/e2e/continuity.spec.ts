import { expect, test, type Page } from '@playwright/test'
import { login, tab } from './support'

// Work in progress stays in place: across pages, saves, slow answers and releases.
test.describe.configure({ mode: 'parallel' })
const tenant = 'TestContinuityWorkbench'
const navigate = (page: Page, name: string) =>
  page.getByRole('navigation', { name: '主要導覽' }).getByRole('link', { name, exact: true }).click()

async function send(page: Page, path: string, data: unknown) {
  const response = await page.request.post('/api/v1' + path, {
    headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': crypto.randomUUID() }, data,
  })
  expect(response.status()).toBe(201)
  return response.json()
}

test('離開報案頁再回來，未送出的內容仍在，登出後清除', async ({ page }) => {
  await login(page, tenant, 'alice')
  await navigate(page, '新增報案')
  const description = page.getByLabel('操作描述')
  await description.fill('接聽中的合成報案')
  await page.getByRole('button', { name: '剛剛發生' }).click()
  const at = page.getByLabel('事發時間')
  await expect(at).toHaveValue(/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d$/)
  const time = await at.inputValue()

  await navigate(page, '工作台')
  await navigate(page, '新增報案')
  await expect(description).toHaveValue('接聽中的合成報案')
  await expect(at).toHaveValue(time)
  await expect(page.getByRole('status').filter({ hasText: '已還原' })).toBeVisible()

  await page.getByRole('button', { name: '更多功能' }).click()
  await page.getByRole('button', { name: '登出' }).click()
  await login(page, tenant, 'alice')
  await navigate(page, '新增報案')
  await expect(description).toHaveValue('')
})

test('接續草稿後離頁再回來，仍更新同一份草稿', async ({ page }) => {
  await login(page, tenant, 'bob')
  await navigate(page, '新增報案')
  const description = page.getByLabel('操作描述')
  await description.fill('合成草稿')
  await page.getByRole('button', { name: '儲存草稿' }).click()
  await expect(page.getByText('合成草稿 · 第 1 版')).toBeVisible()
  await description.fill('合成草稿補充')
  await navigate(page, '工作台')
  await navigate(page, '新增報案')
  await expect(description).toHaveValue('合成草稿補充')
  await expect(page.getByRole('button', { name: '重新載入草稿' })).toBeVisible()
  await page.getByRole('button', { name: '儲存草稿' }).click()
  await expect(page.getByText('合成草稿補充 · 第 2 版')).toBeVisible()
  await expect(page.getByRole('button', { name: '捨棄草稿' })).toHaveCount(1)
})

test('以日曆選擇時間會帶入時區，看不懂的時間會說明', async ({ page }) => {
  await login(page, tenant, 'alice')
  await navigate(page, '新增報案')
  await page.getByLabel('以日曆選擇時間').fill('2026-01-05T09:30')
  const at = page.getByLabel('事發時間')
  await expect(at).toHaveValue(/^2026-01-05T09:30:00[+-]\d\d:\d\d$/)
  await at.fill('昨天下午')
  await expect(page.getByText('看不懂這個時間')).toBeVisible()
})

test('認領只更新該列，已載入的下一頁不會消失', async ({ page }) => {
  await login(page, tenant, 'alice')
  for (let i = 0; i < 52; i++) await send(page, '/cases', { description: '分頁合成案件 ' + i })
  await page.getByRole('searchbox', { name: '搜尋案件' }).fill('分頁合成案件')
  await page.getByRole('button', { name: '查詢' }).click()
  await page.getByRole('button', { name: '載入更多' }).click()
  const links = page.getByRole('table').getByRole('link')
  await expect(links).toHaveCount(52)
  let reads = 0
  page.on('request', request => { if (/\/api\/v1\/cases\?/.test(request.url())) reads++ })
  const last = page.getByRole('row').filter({ has: page.getByText('分頁合成案件 0', { exact: true }) })
  await last.getByRole('button', { name: '認領' }).click()
  await expect(last.getByRole('cell', { name: '處理中', exact: true })).toBeVisible()
  await expect(links).toHaveCount(52)
  await expect(last.getByRole('link')).toBeFocused()
  expect(reads).toBe(0)
})

test('較舊的待辦不在第一頁時仍計入並列出，數量失敗不影響清單', async ({ page }) => {
  await login(page, tenant, 'bob')
  const { record } = await send(page, '/cases', { description: '待辦合成案件 最早' })
  const claimed = await page.request.post('/api/v1/cases/' + record.id + '/actions', {
    headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': 'oldest', 'If-Match': `"${record.version}"` }, data: { action: 'claim' },
  })
  expect(claimed.status()).toBe(200)
  for (let i = 0; i < 51; i++) await send(page, '/cases', { description: '待辦合成案件 ' + i })
  await page.getByRole('searchbox', { name: '搜尋案件' }).fill('待辦合成案件')
  await page.getByRole('button', { name: '查詢' }).click()
  await expect(page.getByRole('button', { name: '全部 52' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('button', { name: '待認領 51' })).toBeVisible()
  const oldest = page.getByRole('row').filter({ hasText: '待辦合成案件 最早' })
  await expect(oldest).toHaveCount(0)
  await page.getByRole('button', { name: '我的待辦 1' }).click()
  await expect(oldest).toBeVisible()
  await expect(page.getByRole('table').getByRole('link')).toHaveCount(1)

  await page.route('**/api/v1/cases/summary?*', route => route.fulfill({ status: 503, json: { code: 'unavailable' } }))
  await page.getByRole('button', { name: /^待認領/ }).click()
  await expect(page.getByText('數量暫時無法讀取')).toBeVisible()
  await expect(page.getByRole('table').getByRole('link')).toHaveCount(50)
  await expect(page.getByRole('button', { name: '載入更多' })).toBeVisible()
  await page.unroute('**/api/v1/cases/summary?*')
  let reads = 0
  page.on('request', request => { if (/\/api\/v1\/cases\?/.test(request.url())) reads++ })
  await page.getByRole('button', { name: '重試讀取數量' }).click()
  await expect(page.getByRole('button', { name: '待認領 51' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('數量暫時無法讀取')).toBeHidden()
  expect(reads).toBe(0)
})

test('慢速查詢時保留現有清單，失敗時不冒充新結果', async ({ page }) => {
  await login(page, tenant, 'bob')
  await send(page, '/cases', { description: '保留在畫面上的合成案件' })
  await navigate(page, '案件中心')
  await page.reload()
  const row = page.getByRole('row').filter({ hasText: '保留在畫面上的合成案件' })
  await expect(row).toBeVisible()
  let release = () => {}
  const held = new Promise<void>(done => { release = done })
  await page.route(/\/api\/v1\/cases\?/, async route => { await held; await route.fulfill({ status: 503, json: { code: 'unavailable' } }) })
  await page.getByRole('button', { name: '查詢' }).click()
  await expect(page.getByRole('region', { name: '案件清單' })).toHaveAttribute('aria-busy', 'true')
  await expect(row).toBeVisible()
  release()
  await expect(page.getByRole('alert').filter({ hasText: '服務暫時無法使用' })).toBeVisible()
  await expect(row).toHaveCount(0)
})

test('未送出的回覆在換案後仍在，儲存時案件內容不閃空', async ({ page }) => {
  await login(page, tenant, 'alice')
  const first = await send(page, '/cases', { description: '寫到一半的合成案件', systemId: 'portal' })
  await page.goto('/cases/' + first.record.id)
  // People read names, not codes.
  await expect(page.getByText('申請系統', { exact: true })).toBeVisible()
  await expect(page.getByText('受理組', { exact: true })).toBeVisible()
  const reply = page.getByLabel('實際回覆內容')
  await tab(page, '處理與回覆')
  await reply.fill('寫到一半的合成回覆')
  await navigate(page, '工作台')
  await page.getByRole('link', { name: first.record.number, exact: true }).first().click()
  await expect(reply).toHaveValue('寫到一半的合成回覆')
  await tab(page, '處理與回覆')
  await expect(page.getByLabel('已實際聯絡並確認回覆內容')).not.toBeChecked()

  const heading = page.getByRole('heading', { name: '寫到一半的合成案件' })
  await heading.evaluate(node => { (node as HTMLElement).dataset.kept = 'yes' })
  await page.getByRole('button', { name: '帶入目前時間' }).click()
  await page.getByLabel('已實際聯絡並確認回覆內容').check()
  await page.getByRole('button', { name: '記錄回覆' }).click()
  const saved = page.getByRole('status').filter({ hasText: '已儲存' })
  await expect(saved).toBeVisible()
  // The button is far below the top, and the answer still has to be seen.
  await expect(saved).toBeInViewport()
  await expect(heading).toHaveAttribute('data-kept', 'yes')
  await expect(reply).toHaveValue('')
})

test('系統異常預設列出未修復，可切換與搜尋', async ({ page }) => {
  await login(page, tenant, 'dev')
  const open = await send(page, '/incidents', { title: '未修復的合成異常' })
  const done = await send(page, '/incidents', { title: '已修復的合成異常' })
  const fixed = await page.request.patch('/api/v1/incidents/' + done.id, {
    headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': 'fix', 'If-Match': '"' + done.version + '"' },
    data: { status: 'fixed', progress: '合成修復' },
  })
  expect(fixed.status()).toBe(200)
  await navigate(page, '系統異常')
  await expect(page.getByRole('link', { name: /未修復的合成異常/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /已修復的合成異常/ })).toHaveCount(0)
  await page.getByLabel('修復進度篩選').selectOption({ label: '已修復' })
  await expect(page.getByRole('link', { name: /已修復的合成異常/ })).toBeVisible()
  await page.getByLabel('修復進度篩選').selectOption({ label: '全部' })
  await page.getByRole('searchbox', { name: '搜尋標題或說明' }).fill('未修復的')
  await page.getByRole('button', { name: '搜尋', exact: true }).click()
  await expect(page.getByRole('link', { name: /已修復的合成異常/ })).toHaveCount(0)

  let reads = 0
  page.on('request', request => { if (/\/api\/v1\/incidents\?/.test(request.url())) reads++ })
  await page.getByRole('link', { name: /未修復的合成異常/ }).click()
  await expect(page.getByRole('heading', { name: open.title })).toBeVisible()
  expect(reads).toBe(0)
})

test('頁面檔案讀不到時說明原因，可重新開啟', async ({ page }) => {
  // Before the idle download has a chance to read them.
  await page.route(/\/assets\/KnowledgeView-.*\.js$/, route => route.fulfill({ status: 404 }))
  await login(page, tenant, 'bob')
  await navigate(page, '知識庫')
  const alert = page.getByRole('alert').filter({ hasText: '無法開啟頁面' })
  await expect(alert).toBeVisible()
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
  await page.unroute(/\/assets\/KnowledgeView-.*\.js$/)
  await alert.getByRole('button', { name: '重新開啟' }).click()
  await expect(page.getByRole('heading', { name: '知識庫', exact: true })).toBeVisible()
})

test('快速鍵移到全域搜尋，提示不擋住內容', async ({ page }) => {
  await login(page, tenant, 'bob')
  await page.keyboard.press('ControlOrMeta+k')
  const search = page.getByRole('searchbox', { name: '全域搜尋' })
  await expect(search).toBeFocused()
  await page.keyboard.type('CS-')
  await expect(search).toHaveValue('CS-')
})
