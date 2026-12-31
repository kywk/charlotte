import { focusWalk, inspect } from './inspect'
import { expect, test } from '@playwright/test'
import { join } from 'node:path'

// Exercise the production bundle without a server or real accounts.
test.describe.configure({ mode: 'parallel' })
test.use({ reducedMotion: 'reduce', colorScheme: 'light' })
for (const [width, height] of [[1440, 900], [390, 844], [1280, 800], [1024, 768], [1920, 1080], [640, 400], [320, 568]]) {
  test('Charlotte 導覽、受理與同案回查 ' + width, async ({ page }) => {
    await page.setViewportSize({ width, height })
    const errors: string[] = []
    page.on('pageerror', error => errors.push(error.message))
    const capture = async (scene: string) => {
      await page.evaluate(() => Promise.all([...document.images].map(img => img.decode())))
      // Nothing is chosen yet, so the page follows the system. A chosen theme is checked twice.
      for (const colorScheme of ['dark', 'light'] as const) {
        await page.emulateMedia({ colorScheme })
        expect(await page.evaluate(inspect, width <= 760), scene + ' ' + colorScheme).toEqual([])
      }
      if (process.env.SCREENSHOTS) await page.screenshot({ path: join(process.env.SCREENSHOTS, 'charlotte-' + scene + '-' + width + '.png') })
    }
    let signedIn = false
    const user = { tenantId: 'demo', userId: '林子晴', roles: ['support_lead'], teamIds: ['care'],
      permissions: ['cases:read', 'cases:write', 'metrics:read'] }
    const at = new Date().toISOString()
    const rows = ['申請送出失敗，未收到案號', '查詢進度時畫面逾時', '附件上傳後無法預覽', '收件確認信尚未送達'].map((summary, i) => ({
      id: String(i), number: 'CS-' + (1042 - i), version: 1, summary, priority: 'P' + (i + 1), ownerId: i === 1 ? '' : user.userId,
      status: ['working', 'new', 'pending_reply', 'waiting'][i], progress: ['completed', 'searching', 'completed', 'waiting_clues'][i],
      teamId: 'care', systemId: 'apply', receivedAt: at, updatedAt: at, resolutionDue: new Date(Date.now() + (i + 1) * 2700000).toISOString(),
    }))
    await page.route('**/*', async route => {
      const req = route.request()
      const url = new URL(req.url())
      const path = url.pathname
      if (!path.startsWith('/api/v1/')) {
        const file = req.isNavigationRequest() ? 'index.html' : path
        return route.fulfill({ path: join('dist', file), headers: { 'Content-Security-Policy': "default-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'" } })
      }
      const api = path.slice(7)
      if (api === '/auth/login') signedIn = req.postDataJSON().username === 'demo'
      if (api === '/auth/logout') signedIn = false
      if (!signedIn && api !== '/auth/logout') return route.fulfill({ status: 401, json: {} })
      if (api === '/cases' && req.method() === 'POST') {
        expect(req.postDataJSON().description).toBe(rows[0]!.summary)
        return route.fulfill({ status: 201, json: { record: rows[0], nextStep: '核對申請紀錄' } })
      }
      if (api === '/cases/0/replies' && req.method() === 'POST') {
        if (req.headers()['if-match'] !== `"${rows[0]!.version}"`) return route.fulfill({ status: 412, json: {} })
        rows[0]!.version++
        return route.fulfill({ json: {} })
      }
      if (api === '/me/preferences' && req.method() === 'PUT') {
        return route.fulfill({ json: { ...req.postDataJSON(), version: 2 } })
      }
      const data: Record<string, unknown> = {
        '/auth/login': user, '/me': user, '/auth/logout': {},
        '/me/preferences': { version: 1, theme: 'light', views: [], columns: ['priority', 'owner', 'status', 'progress', 'due'] },
        '/systems': { items: [{ id: 'apply', name: '線上申請' }] }, '/teams': { items: [{ id: 'care', name: '客服一組' }] },
        '/notifications/summary': { unread: 2, older: false }, '/drafts': { items: [] },
        '/cases': { items: url.searchParams.get('view') === 'urgent' ? rows.slice(0, 1) : rows },
        '/cases/summary': { all: 4, mine: 3, unclaimed: 1, urgent: 1, soon: 1, overdue: 0, reply: 1 },
        '/cases/0': { record: rows[0], nextStep: '請先核對申請是否入件，再回覆報案人。', events: [], attachments: [],
          allowedActions: ['reply'], intake: { description: rows[0]!.summary }, assessment: { summary: '送出時未收到確認，入件結果仍待核對。', preliminary: true, nextSteps: ['核對申請紀錄'] } },
        '/cases/0/incident-suggestions': { items: [] }, '/cases/0/similar': { count: 0, impacts: [] },
      }
      if (!(api in data)) errors.push(api)
      return route.fulfill({ json: data[api] ?? {} })
    })
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    const drawer = width <= 960
    const open = async () => { if (drawer) await button('選單').click() }
    const nav = page.getByRole('navigation', { name: '主要導覽' })
    if (width === 1440) await page.clock.install()
    await page.goto('http://localhost/login')
    await page.getByLabel('租戶代碼').waitFor()
    await capture('login')
    if (width === 390 || width === 1440) expect(await focusWalk(page)).toEqual([])
    const password = page.getByLabel('密碼', { exact: true })
    const login = async (account: string) => {
      await page.getByLabel('租戶代碼').fill('demo')
      await page.getByLabel('帳號', { exact: true }).fill(account)
      await password.fill('synthetic')
      await button('本機登入').click()
    }
    await login('invalid')
    await expect(page.getByRole('alert')).toContainText('登入失敗')
    await expect(password).toHaveValue('')
    await capture('error')
    await login('demo')
    const first = page.getByRole('link', { name: 'CS-1042' })
    await expect(first).toBeVisible()
    await capture('home')
    if (width >= 1280) {
      // Drawn by the shared style, because the policy refuses data: URLs.
      const arrow = await page.getByLabel('發生系統').evaluate(node => getComputedStyle(node).backgroundImage)
      expect(arrow).toContain('linear-gradient')
      expect(arrow).not.toContain('url(')
    }
    if (width <= 760) {
      if (width === 390) await expect(first).toBeInViewport()
      await button('搜尋與篩選').click()
      await page.getByRole('searchbox', { name: '搜尋案件' }).fill('申請')
      await button('收合條件（1）').click()
      await button('搜尋與篩選（1）').click()
      await expect(page.getByRole('searchbox', { name: '搜尋案件' })).toHaveValue('申請')
      await button('清除篩選').click()
      await button('收合條件').click()
    }
    if (width === 1440 || width === 390) {
      await page.getByLabel('選取 CS-1042').check()
      await page.getByLabel('選取 CS-1041').check()
      await expect(button('批次分派（2）')).toBeVisible()
      await button('取消勾選').click()
      await expect(page.getByLabel('選取 CS-1042')).not.toBeChecked()
      await expect(page.getByLabel('選取 CS-1042')).toBeFocused()
    }
    if (width === 390 || width === 1440) {
      expect(await focusWalk(page)).toEqual([])
      await page.evaluate(() => window.scrollTo(0, 0))
    }
    if (drawer) {
      await open()
      await capture('drawer')
      const home = page.getByRole('link', { name: 'Charlotte 首頁' })
      await expect(home).toBeFocused()
      await page.keyboard.press('Shift+Tab')
      await expect(button('更多功能')).toBeFocused()
      await page.keyboard.press('Tab')
      await expect(home).toBeFocused()
      await page.keyboard.press('Escape')
      await expect(button('選單')).toBeFocused()
      await open()
      await page.mouse.click(width - 10, 200)
      await expect(nav).toBeHidden()
    } else {
      await expect(page.locator('#sidebar')).toHaveCSS('width', width >= 1280 ? '248px' : '68px')
      const checkToggle = async (expanded: boolean) => {
        const toggle = button(expanded ? '收合側欄' : '展開側欄')
        await expect(toggle).toHaveAttribute('aria-expanded', String(expanded))
        await expect(page.locator('header')).toHaveCSS('height', '64px')
        await expect(toggle).toHaveCSS('border-radius', '8px')
        await expect(toggle).toHaveCSS('border-left-width', '1px')
        expect(await toggle.boundingBox()).toEqual({ x: (expanded ? 248 : 68) + 20, y: 14, width: 36, height: 36 })
        const icon = toggle.locator('svg')
        await expect(toggle).toHaveAccessibleName(expanded ? '收合側欄' : '展開側欄')
        expect(await icon.boundingBox()).toEqual({ x: (expanded ? 248 : 68) + 27, y: 21, width: 22, height: 22 })
        await expect(icon).toHaveAttribute('viewBox', '0 0 24 24')
        await expect(icon).toHaveAttribute('stroke-width', '1.8')
        await expect(icon).toHaveAttribute('stroke-linecap', 'round')
        await expect(icon).toHaveAttribute('stroke-linejoin', 'round')
        await expect(icon).toHaveAttribute('stroke', 'currentColor')
        await expect(icon).toHaveAttribute('fill', 'none')
        await expect(icon).toHaveAttribute('aria-hidden', 'true')
        await expect(icon.locator('path')).toHaveAttribute('d', expanded
          ? 'M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM9 3v18m6-12-3 3 3 3'
          : 'M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM9 3v18m4-12 3 3-3 3')
      }
      if (width >= 1280) {
        await checkToggle(true)
        await button('收合側欄').press('Enter')
      }
      await checkToggle(false)
      const brand = page.locator('#sidebar .brand')
      await brand.focus()
      await expect(brand.locator('span')).toBeVisible()
      await expect(brand.locator('img')).toHaveCSS('box-shadow', 'none')
      await expect(brand.locator('img')).toHaveCSS('border-width', '0px')
      await capture('rail')
      await button('更多功能').click()
      await capture('railmenu')
      const popup = (await page.locator('#extra').boundingBox())!
      expect(popup.x).toBeGreaterThanOrEqual(68)
      expect(popup.x + popup.width).toBeLessThanOrEqual(width)
      expect(popup.y).toBeGreaterThanOrEqual(0)
      expect(popup.y + popup.height).toBeLessThanOrEqual(height)
      await page.locator('header strong').click()
      await expect(page.locator('#extra')).toBeHidden()
      await nav.getByLabel('案件中心').focus()
      await expect(nav.getByText('案件中心')).toBeVisible()
      await button('展開側欄').click()
      if (width === 1024 || width === 1440) await page.reload()
      await expect(page.locator('#sidebar')).toHaveCSS('width', '248px')
    }
    await open()
    await button('更多功能').click()
    await expect(page.locator('#extra')).not.toContainText('成員管理')
    await expect(page.locator('#extra')).toContainText('站點設定')
    await capture('menu')
    // The menu's own switches must not loosen the rows of the sidebar.
    await expect(page.locator('#sidebar .brand')).toHaveCSS('min-height', '72px')
    const extra = page.locator('#extra')
    const trigger = (await button('更多功能').boundingBox())!
    expect(await extra.boundingBox()).toMatchObject({ x: 14, width: trigger.width })
    expect(trigger.x).toBe(14)
    if (!drawer) expect(trigger.width).toBe(220)
    expect(await extra.evaluate(el => el.scrollWidth === el.clientWidth)).toBe(true)
    await page.keyboard.press('Escape')
    await expect(button('更多功能')).toBeFocused()
    await nav.getByLabel('新增報案').click()
    await expect(page.getByLabel('操作描述')).toBeVisible()
    await expect(page.getByRole('heading', { name: '新增報案', exact: true })).toBeFocused()
    await capture('intake')
    await page.getByLabel('操作描述').fill(rows[0]!.summary)
    await button('受理').click()
    await expect(page.getByRole('heading', { name: /已受理/ })).toBeVisible()
    await open()
    await page.getByRole('link', { name: 'Charlotte 首頁' }).click()
    await page.getByRole('button', { name: /^緊急/ }).click()
    await expect(page.locator('tbody tr')).toHaveCount(1)
    await first.click()
    await expect(page.getByRole('heading', { name: rows[0]!.summary })).toBeVisible()
    await capture('detail')
    if (width === 1440) {
      await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now() + 1000)))
      rows[0]!.version++ // Another operator saved after the detail was loaded.
      const work = page.getByRole('tab', { name: '處理與回覆', exact: true })
      await page.getByRole('tab', { name: '概要', exact: true }).press('End')
      await expect(page.getByRole('tab', { name: '附件與歷程', exact: true })).toBeFocused()
      await page.keyboard.press('ArrowLeft')
      await expect(work).toHaveAttribute('aria-selected', 'true')
      const reply = page.getByLabel('實際回覆內容')
      const confirmed = page.getByLabel('已實際聯絡並確認回覆內容')
      await reply.fill('已電話確認申請進度')
      await button('帶入目前時間').click()
      // What was typed stays while another tab is read.
      await work.press('Home')
      await expect(reply).toBeHidden()
      await work.click()
      await expect(reply).toHaveValue('已電話確認申請進度')
      await confirmed.check()
      await button('記錄回覆').click()
      await expect(confirmed).not.toBeChecked()
      await page.clock.fastForward(4000)
      await expect(page.getByRole('status').filter({ hasText: '版本已變更' })).toBeVisible()
      await expect(reply).toHaveValue('已電話確認申請進度')
      await confirmed.check()
      await button('記錄回覆').click()
      const saved = page.getByRole('status').filter({ hasText: '已儲存。' })
      await expect(saved).toBeVisible()
      await page.clock.fastForward(2999)
      await expect(saved).toBeVisible()
      await page.clock.fastForward(1)
      await expect(saved).toBeHidden()
      await page.clock.resume()
      await page.evaluate(() => window.scrollTo(0, 0))
    }
    await open()
    await button('更多功能').click()
    const themes = extra.getByRole('group', { name: '主題' })
    const languages = extra.getByRole('group', { name: '語言' })
    // Two rows of one menu, theme above language, and nowhere else.
    expect((await themes.boundingBox())!.y).toBeLessThan((await languages.boundingBox())!.y)
    await expect(page.getByRole('group', { name: '主題' })).toHaveCount(1)
    await expect(themes.getByRole('button')).toHaveText(['系統', '淺色', '深色'])
    await expect(languages.getByRole('button')).toHaveText(['繁體中文', 'English'])
    await expect(themes.getByRole('button', { name: '系統' })).toHaveAttribute('aria-pressed', 'true')
    await themes.getByRole('button', { name: '深色' }).click()
    await expect(themes.getByRole('button', { name: '深色' })).toHaveAttribute('aria-pressed', 'true')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await expect(extra).toBeVisible()
    // The sidebar is never brighter than a panel.
    const [side, panel] = await page.evaluate(() => ['#sidebar', '#extra'].map(name => {
      const parts = getComputedStyle(document.querySelector(name)!).backgroundColor.match(/[\d.]+/g)!.map(Number)
      return 0.2126 * parts[0]! + 0.7152 * parts[1]! + 0.0722 * parts[2]!
    }))
    expect(side).toBeLessThanOrEqual(panel!)
    await page.keyboard.press('Escape')
    if (drawer) await page.keyboard.press('Escape')
    await capture('dark')
    await open()
    await button('更多功能').click()
    if (width === 390) {
      await button('登出').focus()
      await page.keyboard.press('Tab')
      await expect(page.getByRole('link', { name: 'Charlotte 首頁' })).toBeFocused()
      await expect(page.locator('#extra')).toBeHidden()
      await button('更多功能').click()
    }
    await button('登出').click()
    await expect(button('本機登入')).toBeVisible()
    if (width === 1440) {
      user.roles = ['admin']
      user.permissions = ['members:manage', 'audit:read']
      await login('demo')
      await expect(nav.getByLabel('日誌來源管理')).toBeVisible()
      await expect(nav.getByLabel('案件中心')).toHaveCount(0)
      await button('更多功能').click()
      await expect(page.locator('#extra')).toContainText('成員管理')
      await expect(page.locator('#extra')).not.toContainText('通知')
      await capture('admin')
    }
    expect(errors).toEqual([])
  })
}

test('登入頁顯示設定切換主題與語言，記住選擇並跟隨系統', async ({ page }) => {
  await page.route('**/*', route => {
    const path = new URL(route.request().url()).pathname
    if (path.startsWith('/api/v1/')) return route.fulfill({ status: 401, json: {} })
    return route.fulfill({ path: join('dist', route.request().isNavigationRequest() ? 'index.html' : path) })
  })
  const html = page.locator('html')
  const ground = () => page.evaluate(() => getComputedStyle(document.documentElement).backgroundColor)
  const light = 'rgb(245, 247, 250)'
  const dark = 'rgb(17, 22, 27)'
  await page.goto('http://localhost/login')
  expect(await ground()).toBe(light)
  await page.emulateMedia({ colorScheme: 'dark' })
  expect(await ground()).toBe(dark)

  await page.getByLabel('租戶代碼').fill('demo')
  await page.locator('#username').fill('demo')
  await page.locator('#password').fill('synthetic')
  await page.locator('form button[type=submit]').click()
  await expect(page.getByRole('alert')).toContainText('登入')
  await expect(page.getByRole('group', { name: '主題' })).toHaveCount(0)
  await page.getByRole('button', { name: '顯示設定' }).click()
  const themes = page.getByRole('group', { name: '主題' })
  await themes.getByRole('button', { name: '淺色' }).click()
  await expect(themes.getByRole('button', { name: '淺色' })).toHaveAttribute('aria-pressed', 'true')
  expect(await ground()).toBe(light)
  for (const colorScheme of ['dark', 'light'] as const) {
    await themes.getByRole('button', { name: colorScheme === 'dark' ? '深色' : '淺色' }).click()
    expect(await page.evaluate(inspect, false)).toEqual([])
  }
  await page.getByRole('group', { name: '語言' }).getByRole('button', { name: 'English' }).click()
  // Applied in place: the menu stays open and what was typed stays.
  await expect(page.getByRole('group', { name: 'Theme' })).toBeVisible()
  await expect(html).toHaveAttribute('lang', 'en')
  await expect(page.locator('#tenant')).toHaveValue('demo')
  await expect(page.locator('#username')).toHaveValue('demo')
  // An error already on screen is translated too.
  await expect(page.getByRole('alert')).not.toContainText(/[\u4e00-\u9fff]/)
  await expect(page).toHaveTitle('Sign in · Charlotte')
  expect(await page.evaluate(() => [localStorage.getItem('dogstack.locale'), localStorage.getItem('charlotte.locale')])).toEqual(['en', null])

  await page.reload()
  await expect(html).toHaveAttribute('lang', 'en')
  await expect(html).toHaveAttribute('data-theme', 'light')
  await page.getByRole('button', { name: 'Display', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Light', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('button', { name: 'English' })).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'System', exact: true }).click()
  await expect(html).not.toHaveAttribute('data-theme')
  await page.emulateMedia({ colorScheme: 'dark' })
  expect(await ground()).toBe(dark)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('group', { name: 'Theme' })).toBeHidden()

  // The website embeds the demo with a fixed theme, which leaves the visitor's own choice alone.
  await page.goto('http://localhost/login?theme=light&lang=zh-TW')
  expect(await ground()).toBe(light)
  await expect(html).toHaveAttribute('lang', 'zh-TW')
  await expect(page.getByLabel('租戶代碼')).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('dogstack.locale'))).toBe('en')
  expect(await page.evaluate(() => localStorage.getItem('dogstack.theme'))).toBeNull()
})
