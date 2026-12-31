import { expect, test, type Page } from '@playwright/test'
import { tab } from './support'

async function login(page: Page, username: 'admin' | 'alice' | 'dev') {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill('TestProviderWorkbench')
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
}

async function openCase(page: Page, description: string) {
  await page.getByRole('link', { name: '案件中心' }).click()
  await page.getByRole('row').filter({ hasText: description }).getByRole('link').click()
  await expect(page.getByRole('heading', { name: description })).toBeVisible()
}

test('管理員停用、改設管道，並在衝突與未核准時保留輸入', async ({ page }) => {
  const endpoint = process.env.PROVIDER_ENDPOINT
  if (!endpoint) throw new Error('請設定 PROVIDER_ENDPOINT')
  await login(page, 'admin')
  await page.getByRole('link', { name: '分析管道' }).click()
  const current = page.getByRole('region', { name: '目前設定' })
  await expect(current.getByText('已啟用', { exact: true })).toBeVisible()
  await expect(current).toContainText(endpoint)
  await expect(current).toContainText('llm-main')
  await expect(page.getByText('不會自動轉送其他管道')).toBeVisible()
  await expect(page.locator('body')).not.toContainText('synthetic-credential')
  await expect(page.locator('input[type=password]')).toHaveCount(0)

  const other = await page.context().newPage()
  await other.goto('/analysis-provider')
  await expect(other.getByRole('textbox', { name: '模型' })).toHaveValue('synthetic')
  page.once('dialog', dialog => dialog.accept())
  const sent = page.waitForRequest(request => request.method() === 'PATCH')
  await page.getByRole('button', { name: '停用分析管道' }).click()
  const request = await sent
  expect(request.postDataJSON()).toEqual({ provider: null })
  expect(request.headers()['if-match']).toMatch(/^"\d+"$/)
  expect(request.headers()['idempotency-key']).toBeTruthy()
  await expect(current.getByText('已停用', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '停用分析管道' })).toHaveCount(0)

  // The other tab still holds the version from before the change.
  await other.getByLabel('管道類型').selectOption('corgi')
  await expect(other.getByRole('textbox', { name: '模型' })).toHaveCount(0)
  await other.getByLabel('端點').fill('https://corgi.example.test')
  await other.getByLabel('專案').fill('synthetic')
  await other.getByLabel('Agent 別名').fill('unapproved')
  await other.getByLabel('憑證參照').fill('corgi-main')
  await other.getByLabel('逾時').fill('4000')
  const save = other.getByRole('button', { name: '儲存並啟用' })
  await save.click()
  await expect(other.getByRole('status').filter({ hasText: '版本已變更，未送出內容已保留' })).toBeVisible()
  await expect(other.getByText('已停用', { exact: true })).toBeVisible()
  await expect(other.getByLabel('Agent 別名')).toHaveValue('unapproved')
  await save.click()
  await expect(other.getByRole('alert')).toContainText('部署端尚未核准')
  await expect(other.getByLabel('Agent 別名')).toHaveValue('unapproved')
  await expect(other.getByLabel('逾時')).toHaveValue('4000')
  await other.getByLabel('Agent 別名').fill('triage')
  await save.click()
  await expect(other.getByRole('status').filter({ hasText: '已儲存' })).toBeVisible()
  await expect(other.getByText('經 Corgi 呼叫的 Agent').first()).toBeVisible()
  await expect(other.getByText('已啟用', { exact: true })).toBeVisible()
  other.once('dialog', dialog => dialog.accept())
  await other.getByRole('button', { name: '停用分析管道' }).click()
  await expect(other.getByText('已停用', { exact: true })).toBeVisible()
})

test('停用後客服仍可帶入草稿，自行確認並記錄回覆', async ({ page }) => {
  await login(page, 'alice')
  await expect(page.getByRole('link', { name: '分析管道' })).toHaveCount(0)
  await page.goto('/analysis-provider')
  await expect(page.getByRole('alert')).toContainText('無權讀取分析管道')
  await openCase(page, '合成申請分析完成')
  await expect(page.getByText('初步研判，仍待查證。portal 送出失敗。')).toBeVisible()
  await expect(page.getByText('可能異常系統　core')).toBeVisible()
  await expect(page.getByText('待補問　portal 畫面是否顯示案號？')).toBeVisible()
  await expect(page.getByText(/後續服務可能沒有回應|後續服務已有紀錄|合成缺口|支持證據|反對證據/)).toHaveCount(0)
  await tab(page, '處理與回覆')
  await page.getByRole('button', { name: '帶入建議回覆' }).click()
  const record = page.getByRole('button', { name: '記錄回覆' })
  await expect(record).toBeDisabled()
  await page.getByLabel('實際回覆內容').fill('已致電說明，申請結果仍在確認。')
  await page.getByRole('button', { name: '帶入目前時間' }).click()
  await page.getByRole('checkbox', { name: '已實際聯絡並確認回覆內容' }).check()
  await record.click()
  await expect(page.getByRole('status').filter({ hasText: '已儲存' })).toBeVisible()
  await tab(page, '附件與歷程')
  const reply = page.getByRole('article').filter({ hasText: '實際回覆' })
  await expect(reply).toContainText('已致電說明，申請結果仍在確認。')
  await expect(page.getByLabel('實際回覆內容')).toHaveValue('')
})

test('工程師以鍵盤由假設核對反對證據', async ({ page }) => {
  await login(page, 'dev')
  await openCase(page, '合成申請分析完成')
  await tab(page, '調查與證據')
  const finding = page.getByRole('region', { name: '分析結果' }).getByRole('article').filter({ hasText: '後續服務可能沒有回應' })
  await expect(finding).toContainText('反證說明　後續服務已有紀錄。')
  const citations = finding.getByRole('button', { name: /^事件 ·/ })
  await expect(citations).toHaveCount(2)
  await citations.last().focus()
  await page.keyboard.press('Enter')
  await expect(page.locator(':focus')).toContainText('事件證據')
  await expect(page.getByText('索引 core · 文件 doc-core')).toBeVisible()
  await citations.first().focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText('索引 edge · 文件 doc-edge')).toBeVisible()
})

for (const { description, state, next } of [
  { description: '合成申請受理不明', state: '無法確認受理', next: '不會自動重送' },
  { description: '合成申請分析遭拒', state: '未完成', next: '分析未能完成' },
  { description: '合成申請分析取消', state: '已取消', next: '補充線索重新調查' },
]) {
  test(`分析${state}時兩種角色都有下一步`, async ({ page }) => {
    await login(page, 'dev')
    await openCase(page, description)
    await expect(page.getByText('AI 分析　' + state)).toBeVisible()
    await expect(page.getByRole('paragraph').filter({ hasText: next })).toBeVisible()
    await page.getByRole('button', { name: '查看事件時間線' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.locator(':focus')).toHaveText('事件時間線')

    await page.getByRole('button', { name: '更多功能' }).click()
    await page.getByRole('button', { name: '登出' }).click()
    await expect(page.getByRole('button', { name: '本機登入' })).toBeVisible()
    await login(page, 'alice')
    await openCase(page, description)
    await page.setViewportSize({ width: 800, height: 900 })
    await expect(page.getByRole('paragraph').filter({ hasText: next })).toBeVisible()
    await expect(page.getByRole('button', { name: '查看事件時間線' })).toHaveCount(0)
    await page.getByRole('button', { name: '補充線索重新調查' }).focus()
    await page.keyboard.press('Enter')
    await expect(page.locator(':focus')).toHaveText('補件與確認候選')
  })
}
