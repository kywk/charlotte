import { expect, test, type Page } from '@playwright/test'
import { login, tab } from './support'

// The forms of the case page hold what was typed through failures, conflicts and new results.
test.describe.configure({ mode: 'parallel' })
const tenant = 'TestCaseFormsWorkbench'

async function send(page: Page, path: string, data: unknown, version?: number) {
  const response = await page.request.post('/api/v1' + path, {
    headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': crypto.randomUUID(), ...(version && { 'If-Match': `"${version}"` }) }, data,
  })
  expect(response.ok()).toBe(true)
  return response.json()
}
const section = (page: Page, name: string) =>
  page.locator('section').filter({ has: page.getByRole('heading', { name, exact: true }) })

test('儲存後讀取失敗，其他表單未送出的內容仍在', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '合成重讀案件' })
  await page.goto('/cases/' + record.id)
  const actions = section(page, '案件操作'), more = section(page, '補件與確認候選')
  const reply = page.getByLabel('實際回覆內容')
  await tab(page, '處理與回覆')
  await reply.fill('未送出的合成回覆')
  await tab(page, '調查與證據')
  await more.getByLabel('錯誤碼').fill('E-900')
  await more.getByLabel('補件原因').fill('未送出的補件')
  await tab(page, '處理與回覆')
  await actions.getByRole('combobox').first().selectOption({ label: '認領' })
  await actions.getByLabel('原因或處理結果').fill('合成認領')

  const path = '**/api/v1/cases/' + record.id
  await page.route(path, route => route.fulfill({ status: 503, json: { code: 'unavailable' } }))
  await actions.getByRole('button', { name: '確認操作' }).click()
  await expect(page.getByRole('alert').filter({ hasText: '服務暫時無法使用' })).toBeVisible()
  await expect(reply).toHaveCount(0)
  await page.unroute(path)
  await page.getByRole('button', { name: '重新載入' }).click()

  await expect(reply).toHaveValue('未送出的合成回覆')
  await tab(page, '調查與證據')
  await expect(more.getByLabel('錯誤碼')).toHaveValue('E-900')
  await expect(more.getByLabel('補件原因')).toHaveValue('未送出的補件')
  await tab(page, '處理與回覆')
  await expect(actions.getByRole('combobox').first()).toHaveValue('')
  await expect(actions.getByLabel('原因或處理結果')).toHaveValue('')

  await tab(page, '調查與證據')
  const posted = page.waitForRequest(request => request.method() === 'POST' && request.url().endsWith('/investigations'))
  await more.getByRole('button', { name: '送出調查' }).click()
  const body = (await posted).postDataJSON()
  expect(body).toMatchObject({ reason: '未送出的補件', clues: { errorCode: 'E-900' } })
  expect(Object.keys(body.clues)).toEqual(['errorCode'])
  await expect(page.getByRole('status').filter({ hasText: '已儲存' })).toBeVisible()
  await expect(more.getByLabel('補件原因')).toHaveValue('')
  await expect(reply).toHaveValue('未送出的合成回覆')
})

test('案件被別人更新後，操作的輸入仍在，須核對後再送出', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '合成衝突案件' })
  await page.goto('/cases/' + record.id)
  const actions = section(page, '案件操作')
  await tab(page, '處理與回覆')
  const choice = actions.getByRole('combobox').first()
  await choice.selectOption({ label: '分派' })
  await expect(actions.getByLabel('團隊代碼')).toBeVisible()
  await choice.selectOption({ label: '調整優先級' })
  await expect(actions.getByLabel('團隊代碼')).toHaveCount(0)
  await actions.getByRole('combobox').nth(1).selectOption('P1')
  await actions.getByLabel('原因或處理結果').fill('合成升級')
  await send(page, '/cases/' + record.id + '/actions', { action: 'claim' }, record.version)
  await actions.getByRole('button', { name: '確認操作' }).click()
  await expect(page.getByRole('status').filter({ hasText: '未送出內容已保留' })).toBeVisible()
  await expect(choice).toHaveValue('reprioritize')
  await expect(actions.getByRole('combobox').nth(1)).toHaveValue('P1')
  await actions.getByRole('button', { name: '確認操作' }).click()
  await expect(page.getByRole('status').filter({ hasText: '已儲存' })).toBeVisible()
  await expect(page.locator('.case-meta')).toContainText('P1')
  await expect(choice).toHaveValue('')
})

// No log source runs here, so the investigation is what the page is told it is.
async function investigated(page: Page) {
  const { record } = await send(page, '/cases', { description: '合成調查案件' })
  const state = { run: 'run-1', gaps: ['log-a', 'log-b'], candidates: ['one', 'two'] }
  const sent: unknown[] = []
  await page.route('**/api/v1/cases/' + record.id, async route => {
    const response = await route.fetch(), detail = await response.json()
    Object.assign(detail.record, { runId: state.run, progress: 'awaiting_candidate' })
    await route.fulfill({ response, json: detail })
  })
  await page.route('**/api/v1/cases/' + record.id + '/investigations/*', route => route.fulfill({ json: {
    run: { id: state.run, caseId: record.id, revision: 1, progress: 'awaiting_candidate' }, nextStep: '確認候選',
    coverage: [{ phase: 'candidate_search', coverage: 'partial', candidateCount: 2, canAutoSelect: false,
      sources: state.gaps.map(sourceId => ({ sourceId, status: 'timeout', hits: null, from: record.receivedAt, to: record.receivedAt })) }],
    candidates: state.candidates.map((id, i) => ({ id, at: record.receivedAt, offsetSeconds: i })),
  } }))
  await page.route(/\/investigations(\/[^/]+\/retry)?$/, route => {
    sent.push([new URL(route.request().url()).pathname.split(record.id)[1], route.request().postDataJSON()])
    return route.fulfill({ status: 202, json: {} })
  })
  await page.goto('/cases/' + record.id)
  return { state, sent }
}

test('確認候選與重試來源只送出所選項目', async ({ page }) => {
  await login(page, tenant, 'dev')
  const { sent } = await investigated(page)
  const more = section(page, '補件與確認候選')
  await tab(page, '調查與證據')
  await more.getByLabel('錯誤碼').fill('E-901')
  await more.getByLabel('候選操作').selectOption('two')
  await expect(more.getByLabel('錯誤碼')).toHaveCount(0)
  await more.getByLabel('確認原因').fill('合成確認')
  await more.getByRole('button', { name: '確認候選' }).click()
  await expect(more.getByLabel('候選操作')).toHaveValue('')
  await page.getByLabel('缺漏來源').selectOption('log-b')
  await page.getByLabel('重試原因').fill('合成重試')
  await page.getByRole('button', { name: '重試指定來源' }).click()
  await expect(page.getByLabel('重試原因')).toHaveValue('')
  expect(sent).toEqual([
    ['/investigations', { previousRunId: 'run-1', candidateId: 'two', reason: '合成確認' }],
    ['/investigations/run-1/retry', { sourceIds: ['log-b'], reason: '合成重試' }],
  ])
  await more.getByLabel('補件原因').fill('只有原因')
  await more.getByRole('button', { name: '送出調查' }).click()
  await expect(page.getByRole('alert').filter({ hasText: '請提供至少一項線索' })).toBeVisible()
  expect(sent).toHaveLength(2)
})

test('調查換版後，原候選與來源缺口須重新確認', async ({ page }) => {
  await login(page, tenant, 'dev')
  const { state } = await investigated(page)
  const more = section(page, '補件與確認候選')
  await tab(page, '調查與證據')
  await more.getByLabel('候選操作').selectOption('one')
  await more.getByLabel('確認原因').fill('保留的確認原因')
  await page.getByLabel('缺漏來源').selectOption('log-a')
  await page.getByLabel('重試原因').fill('舊的重試原因')
  state.run = 'run-2'
  await page.getByRole('button', { name: '重新載入' }).click()
  const notice = page.getByRole('status').filter({ hasText: '原候選已失效，請重新確認調查結果。' })
  await expect(notice).toContainText('來源缺口已更新，請重新確認。')
  await expect(more.getByLabel('候選操作')).toHaveValue('')
  await expect(more.getByLabel('補件原因')).toHaveValue('保留的確認原因')
  await expect(page.getByLabel('缺漏來源')).toHaveValue('')
  await expect(page.getByLabel('重試原因')).toHaveValue('')
})

test('AI 送件中先顯示等待，調查完成後停止等待並提示無法確認受理', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '合成等待分析' })
  let finished = false
  await page.route('**/api/v1/cases/' + record.id, async route => {
    const response = await route.fetch(), detail = await response.json()
    Object.assign(detail.record, { runId: 'round', progress: finished ? 'completed' : 'analyzing' })
    await route.fulfill({ response, json: detail })
  })
  await page.route('**/investigations/round', route => route.fulfill({ json: {
    run: { id: 'round', caseId: record.id, revision: 1, progress: finished ? 'completed' : 'analyzing' },
    providerState: 'unknown', nextStep: finished ? '請核對既有紀錄' : '正在等待 AI 回應',
    selectedId: 'first', candidates: [{ id: 'first', at: record.receivedAt, offsetSeconds: 0 }],
    coverage: [
      { phase: 'candidate_search', coverage: 'complete', candidateCount: 1, canAutoSelect: true },
      { phase: 'downstream', coverage: 'partial', candidateCount: 1, canAutoSelect: false,
        sources: [{ sourceId: 'private-log-a', status: 'timeout', hits: null }] },
    ],
  } }))
  await page.goto('/cases/' + record.id)
  const history = page.getByRole('region', { name: '盤查歷程' })
  await expect(history.getByRole('listitem')).toHaveText([
    /^受理/, '入口日誌已查完，已確認操作', '下游日誌部分來源未查完', 'AI 研判等待回應',
  ])
  await expect(page.locator('body')).not.toContainText('private-log-a')
  await expect(history).toContainText('正在等待 AI 回應')
  const progress = page.getByRole('progressbar', { name: '調查進行中' })
  await expect(progress).toBeVisible()
  await expect(page.locator('.case-meta')).toContainText('等待回應')
  await expect(page.getByRole('group', { name: '分析未完成的後續處理' })).toHaveCount(0)
  finished = true
  await expect(progress).toHaveCount(0, { timeout: 12000 })
  await expect(page.locator('.case-meta')).toContainText('無法確認受理')
  await expect(history).toContainText('無法確認受理')
  await expect(history).toContainText('請核對既有紀錄')
  await expect(history).not.toContainText('等待回應')
})

test('盤查歷程只標示目前可用的初判，撤回查證資料後不沿用舊版結果', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '合成研判可見性' })
  let visible = true
  await page.route('**/api/v1/cases/' + record.id, async route => {
    const response = await route.fetch(), detail = await response.json()
    Object.assign(detail.record, { runId: 'review', progress: 'completed' })
    await route.fulfill({ response, json: detail })
  })
  await page.route('**/investigations/review', route => route.fulfill({ json: {
    run: { id: 'review', caseId: record.id, revision: 2, progress: 'completed' },
    providerState: 'completed', candidates: [],
    coverage: visible ? [{ phase: 'candidate_search', coverage: 'complete', candidateCount: 1 }] : [],
    nextStep: visible ? '請查證初判' : '來源範圍已變更，請重新調查。',
    assessment: visible ? { preliminary: true, aiAssisted: true, summary: '合成初判', nextSteps: [] } : undefined,
  } }))
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/cases/' + record.id)
  const history = page.getByRole('region', { name: '盤查歷程' })
  await expect(history).toContainText('已取得初判，仍待查證')
  await expect(history).toContainText('1 筆候選')
  visible = false
  await page.getByRole('button', { name: '重新載入', exact: true }).click()
  await expect(history).toContainText('來源範圍已變更')
  await expect(history).toContainText('無可顯示的初判')
  await expect(history).not.toContainText(/入口日誌|已取得初判/)
  await expect(page.getByText('合成初判')).toHaveCount(0)
})

test('描述受理後以時間與錯誤碼接續同案調查', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '線上申請無法送出' })
  await page.goto('/cases/' + record.id)
  const ask = page.getByRole('region', { name: '詢問報案人' })
  const submit = ask.getByRole('button', { name: '確認補件並繼續調查' })
  await ask.getByLabel('畫面上的錯誤代碼是什麼？').fill('E-17')
  await expect(submit).toBeDisabled()
  await ask.getByLabel('大約在什麼時間操作？').fill('2026-01-02T10:15')
  const sent = page.waitForRequest(request => request.method() === 'POST' && request.postData()?.includes('E-17') === true)
  await submit.click()
  expect((await sent).postDataJSON()).toMatchObject({ reason: '依來電者補充的操作資訊繼續調查' })
  await expect(page.locator('.case-meta')).toContainText('搜尋中')
  await expect(ask).toHaveCount(0)
})

test('英文介面補問線索時帶入英文理由', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '線上申請無法送出' })
  await page.goto('/cases/' + record.id + '?lang=en')
  const ask = page.getByRole('region', { name: 'Ask the caller' })
  await ask.getByLabel('What error code was shown?').fill('E-18')
  await ask.getByLabel('About when did it happen?').fill('2026-01-02T10:15')
  const sent = page.waitForRequest(request => request.method() === 'POST' && request.postData()?.includes('E-18') === true)
  await ask.getByRole('button', { name: 'Add clues and continue' }).click()
  expect((await sent).postDataJSON()).toMatchObject({ reason: 'Continue the investigation with details from the caller' })
  await expect(ask).toHaveCount(0)
})

test('應對話術不會覆寫客服草稿或代為確認', async ({ page }) => {
  await login(page, tenant, 'alice')
  const { record } = await send(page, '/cases', { description: '查詢失敗' })
  await page.goto('/cases/' + record.id)
  const use = page.getByRole('button', { name: '帶入應對話術' })
  await use.click()
  const body = page.getByLabel('實際回覆內容')
  await expect(page.getByRole('tab', { name: '處理與回覆' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.locator(':focus')).toHaveText('客服回覆')
  await expect(body).toHaveValue(/請勿提供密碼/)
  await body.fill('人工核對中')
  await tab(page, '概要')
  await expect(use).toBeDisabled()
  await tab(page, '處理與回覆')
  await expect(page.getByLabel('已實際聯絡並確認回覆內容')).not.toBeChecked()
  await expect(page.getByRole('button', { name: '記錄回覆', exact: true })).toBeDisabled()
})
