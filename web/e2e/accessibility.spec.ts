import { focusWalk, inspect } from './inspect'
import { expect, test, type Locator, type Page } from '@playwright/test'

test.describe.configure({ mode: 'parallel' })
const tenant = 'TestAccessibilityWorkbench'
const sizes = [['wide', 1280, 900], ['narrow', 390, 844]] as const

async function tabTo(page: Page, target: Locator) {
  await expect(target).toBeVisible()
  for (let i = 0; i < 120; i++) {
    if (await target.evaluate(node => node === document.activeElement)) return
    await page.keyboard.press('Tab')
  }
  throw new Error('鍵盤無法到達 ' + target)
}

async function press(page: Page, target: Locator, key = 'Enter') {
  await tabTo(page, target)
  await page.keyboard.press(key)
}

/** Moves along the tabs with the arrow keys. Only the open tab is a stop for the Tab key. */
async function openTab(page: Page, name: string) {
  const target = page.getByRole('tab', { name, exact: true })
  await tabTo(page, page.getByRole('tab', { selected: true }))
  await page.keyboard.press('Home')
  for (let i = 0; i < 8 && await target.getAttribute('aria-selected') !== 'true'; i++) await page.keyboard.press('ArrowRight')
  await expect(target).toBeFocused()
  await expect(target).toHaveAttribute('aria-selected', 'true')
}

async function keyboardLogin(page: Page, username: string) {
  await page.goto('/')
  await tabTo(page, page.getByLabel('租戶代碼'))
  await page.keyboard.type(tenant)
  await tabTo(page, page.getByLabel('帳號', { exact: true }))
  await page.keyboard.type(username)
  await tabTo(page, page.getByLabel('密碼', { exact: true }))
  await page.keyboard.type(process.env.DEMO_PASSWORD!)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeFocused()
}

async function audit(page: Page, name: string, found: Set<string>, loading = false) {
  if (!loading) {
    await page.waitForLoadState('networkidle')
    await expect(page.getByText(/正在(載入|讀取|計算)/)).toHaveCount(0)
    await page.locator('main details').evaluateAll(nodes => nodes.forEach(node => { (node as HTMLDetailsElement).open = true }))
  }
  for (const [size, width, height] of sizes) {
    await page.setViewportSize({ width, height })
    for (const theme of ['淺色', '深色']) {
      const dark = theme === '深色'
      await page.evaluate(on => document.documentElement.classList.toggle('dark', on), dark)
      for (const problem of await page.evaluate(inspect, size === 'narrow')) found.add(`${name} ${size} ${theme} ${problem}`)
      for (const problem of await focusWalk(page)) found.add(`${name} ${size} ${theme} ${problem}`)
      if (process.env.SCREENSHOTS) await page.screenshot({ path: `${process.env.SCREENSHOTS}/${name}-${size}-${dark ? 'dark' : 'light'}.png`, fullPage: true })
    }
  }
  await page.evaluate(() => document.documentElement.classList.remove('dark'))
  await page.setViewportSize({ width: 1280, height: 900 })
}

async function auditTabs(page: Page, name: string, found: Set<string>) {
  await page.waitForLoadState('networkidle')
  const tabs = page.getByRole('tab')
  const count = await tabs.count()
  if (!count) return audit(page, name, found)
  for (let i = 0; i < count; i++) {
    await tabs.nth(i).click()
    await audit(page, `${name} ${await tabs.nth(i).textContent()}`, found)
  }
}

test.beforeEach(async ({ page }) => {
  // The content security policy refuses injected style elements, not constructed sheets.
  await page.addInitScript(() => {
    const sheet = new CSSStyleSheet()
    sheet.replaceSync('* { transition: none !important; animation: none !important }')
    document.adoptedStyleSheets = [sheet]
  })
})

test('只用鍵盤登入、受理與篩選，換頁後焦點與標題跟著移動', async ({ page }) => {
  await keyboardLogin(page, 'alice')
  await expect(page).toHaveTitle('工作台 · Charlotte')

  await page.reload()
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
  await page.keyboard.press('Tab')
  const skip = page.getByRole('link', { name: '跳到主要內容' })
  await expect(skip).toBeFocused()
  await expect(skip).toBeInViewport()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('main')).toBeFocused()

  const nav = page.getByRole('navigation', { name: '主要導覽' })
  await press(page, nav.getByRole('link', { name: '新增報案' }))
  await expect(page.getByRole('heading', { name: '新增報案', exact: true })).toBeFocused()
  await expect(page).toHaveTitle('新增報案 · Charlotte')
  await expect(nav.getByRole('link', { name: '新增報案' })).toHaveAttribute('aria-current', 'page')
  await tabTo(page, page.getByLabel('操作描述'))
  await page.keyboard.type('鍵盤受理的合成案件')
  await press(page, page.getByRole('button', { name: '受理', exact: true }))
  await expect(page.getByRole('heading', { name: /已受理/ })).toBeVisible()

  await press(page, nav.getByRole('link', { name: '案件中心' }))
  await expect(page.getByRole('heading', { name: '案件中心' })).toBeFocused()
  const search = page.getByRole('searchbox', { name: '搜尋案件' })
  await tabTo(page, search)
  await page.keyboard.type('鍵盤受理')
  await page.keyboard.press('Enter')
  const rows = page.getByRole('table').getByRole('row')
  await expect(rows).toHaveCount(2)
  await expect(search).toBeFocused()

  await press(page, rows.nth(1).getByRole('link'))
  await expect(page.getByRole('heading', { name: '鍵盤受理的合成案件' })).toBeFocused()
  // The title stays in browser history, so it never carries case data.
  await expect(page).toHaveTitle('案件詳情 · Charlotte')
  await expect(nav.getByRole('link', { name: '案件中心' })).toHaveAttribute('aria-current', 'true')
  await press(page, nav.getByRole('link', { name: '案件中心' }))
  await expect(search).toHaveValue('鍵盤受理')
  await expect(rows.nth(1).getByRole('link')).toBeFocused()
})

test('窄螢幕以鍵盤開關導覽，新增報案常駐', async ({ page }) => {
  await keyboardLogin(page, 'alice')
  await page.setViewportSize({ width: 390, height: 844 })
  const menu = page.getByRole('button', { name: '選單' })
  const nav = page.getByRole('navigation', { name: '主要導覽' })
  const incidents = nav.getByRole('link', { name: '系統異常' })
  await expect(page.getByRole('link', { name: '新增報案' })).toBeVisible()
  await expect(incidents).toBeHidden()
  await expect(menu).toHaveAttribute('aria-expanded', 'false')
  await press(page, menu)
  await expect(page.locator('header .toggle')).toHaveAttribute('aria-expanded', 'true')
  await tabTo(page, incidents)
  await page.keyboard.press('Escape')
  await expect(incidents).toBeHidden()
  await expect(menu).toBeFocused()
  await page.keyboard.press('Enter')
  await press(page, incidents)
  await expect(page.getByRole('heading', { name: '系統異常' })).toBeFocused()
  await expect(incidents).toBeHidden()
  await expect(menu).toHaveAttribute('aria-expanded', 'false')
})

test('以鍵盤選取服務後定位到事件與證據，背景更新不搶焦點', async ({ page }) => {
  await keyboardLogin(page, 'dev')
  await press(page, page.getByRole('row').filter({ hasText: '合成無障礙案件' }).getByRole('link'))
  await openTab(page, '調查與證據')
  const node = page.getByRole('button', { name: /^core ·/ })
  await expect(node).toBeVisible({ timeout: 20000 })
  await press(page, node)
  await expect(page.getByLabel('篩選服務')).toHaveValue('core')
  const evidence = page.getByRole('heading', { name: /^事件證據/ })
  await expect(evidence).toBeFocused()
  await expect(evidence).toBeInViewport()
  await expect(page.getByText('索引 core · 文件 doc-core')).toBeVisible()

  const reload = page.getByRole('button', { name: '重新載入', exact: true })
  await tabTo(page, reload)
  await page.keyboard.press('Enter')
  await page.waitForLoadState('networkidle')
  await expect(reload).toBeFocused()
})

test('輪詢更新不搶走焦點，輸入期間暫停更新', async ({ page }) => {
  // Keeps the case reported as running so that it keeps polling.
  let reads = 0
  await page.route(/\/api\/v1\/cases\/[^/?]+(\/investigations\/[^/?]+)?$/, async route => {
    const response = await route.fetch()
    const body = await response.json()
    if (body.record) { body.record.progress = 'searching'; reads++ }
    if (body.run) body.run.progress = 'searching'
    await route.fulfill({ response, json: body })
  })
  await keyboardLogin(page, 'alice')
  await press(page, page.getByRole('row').filter({ hasText: '合成無障礙案件' }).getByRole('link'))
  const reload = page.getByRole('button', { name: '重新載入', exact: true })
  await tabTo(page, reload)
  const before = reads
  await expect.poll(() => reads, { timeout: 9000 }).toBeGreaterThan(before)
  await expect(reload).toBeFocused()

  await openTab(page, '處理與回覆')
  const reply = page.getByLabel('實際回覆內容')
  // Focus alone pauses the polling, before there is any draft to protect.
  await tabTo(page, reply)
  await page.waitForLoadState('networkidle')
  const paused = reads
  await page.waitForTimeout(6500)
  expect(reads).toBe(paused)
  await expect(reply).toBeFocused()
  await page.keyboard.type('尚未送出的回覆')
  await expect(reply).toHaveValue('尚未送出的回覆')
})

test('客服的畫面與網路回應都沒有技術資料', async ({ page }) => {
  const bodies: Promise<string>[] = []
  page.on('response', response => {
    if (response.url().includes('/api/v1/')) bodies.push(response.text().catch(() => ''))
  })
  await keyboardLogin(page, 'alice')
  await press(page, page.getByRole('row').filter({ hasText: '合成無障礙案件' }).getByRole('link'))
  await openTab(page, '調查與證據')
  await expect(page.getByText('下游查證 · 完整', { exact: true })).toBeVisible({ timeout: 20000 })
  await expect(page.getByRole('heading', { name: '事件時間線' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: '服務呼叫圖' })).toHaveCount(0)
  const received = (await Promise.all(bodies)).join('\n')
  expect(received).toContain('合成無障礙案件')
  expect(received).not.toMatch(/doc-core|doc-edge|"evidence"|"origins"|snapshotRef/)
})

for (const user of ['alice', 'bob', 'carl', 'dev', 'rita', 'admin']) {
  test(`九畫面在兩種寬度與主題下可讀、可操作（${user}）`, async ({ page }) => {
    test.setTimeout(180000)
    const found = new Set<string>()
    if (user === 'alice') {
      await page.goto('/')
      await audit(page, '登入', found)
    }
    await keyboardLogin(page, user)
    const nav = page.getByRole('navigation', { name: '主要導覽' })
    const paths = await nav.getByRole('link').evaluateAll(links => links.map(link => link.getAttribute('href')!))
    for (const path of paths) {
      const link = nav.locator(`a[href="${path}"]`)
      await link.click()
      // The page before stays until the next one has loaded, and its tabs with it.
      await expect(link).toHaveAttribute('aria-current', 'page')
      await auditTabs(page, user + path, found)
    }
    if (paths.includes('/cases')) {
      await nav.locator('a[href="/cases"]').click()
      await page.getByRole('row').filter({ hasText: '合成無障礙案件' }).getByRole('link').click()
      await expect(page.getByRole('heading', { name: '合成無障礙案件' })).toBeVisible()
      await auditTabs(page, user + '/case', found)
    }
    if (['alice', 'rita'].includes(user)) {
      await page.goto('/knowledge?id=' + process.env.ARTICLE_ID)
      await expect(page.getByRole('heading', { name: '合成案例' })).toBeVisible()
      await audit(page, user + '/article', found)
    }
    if (user === 'admin') {
      await nav.locator('a[href="/log-sources"]').click()
      await page.getByRole('button', { name: '修改' }).first().click()
      await audit(page, user + '/source-form', found)
    }
    expect([...found]).toEqual([])
  })
}

test('載入中與錯誤狀態同樣可讀、可操作', async ({ page }) => {
  test.setTimeout(180000)
  const found = new Set<string>()
  await keyboardLogin(page, 'alice')
  const screens = [['/cases', 'cases'], ['/incidents', 'incidents'], ['/knowledge', 'knowledge'], ['/statistics', 'metrics'], ['/settings', 'settings']]
  for (const [path, api] of screens) {
    const pattern = new RegExp(`/api/v1/${api}([/?]|$)`)
    await page.route(pattern, () => {})
    await page.goto(path!)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await audit(page, '載入中' + path, found, true)
    await page.unroute(pattern)
    await page.route(pattern, route => route.fulfill({ status: 503, json: { code: 'unavailable' } }))
    await page.goto(path!)
    await expect(page.getByRole('main').getByRole('alert').first()).toBeVisible()
    await audit(page, '錯誤' + path, found, true)
    await page.unroute(pattern)
  }
  expect([...found]).toEqual([])
})
