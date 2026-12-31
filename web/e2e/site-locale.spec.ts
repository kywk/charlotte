import { expect, test, type TestInfo } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'

// A standalone run builds into this test's private output, never into a supplied directory.
async function serve(info: TestInfo) {
  const supplied = process.env.CHARLOTTE_SITE_DIR
  const outDir = supplied ? resolve(supplied) : info.outputPath('site')
  if (!supplied) {
    execFileSync(process.execPath, [resolve(info.project.testDir, '../../scripts/site/build.mjs'), '--out', outDir])
  }
  expect(existsSync(resolve(outDir, 'demo/index.html')), 'Use an assembled site with the Demo').toBe(true)
  const { preview } = await import('vite')
  const server = await preview({ configFile: false, build: { outDir }, preview: { host: '127.0.0.1', port: 0 } })
  return { base: server.resolvedUrls!.local[0]!, close: () => new Promise<void>(done => server.httpServer.close(() => done())) }
}

test('英文介面逐頁沒有殘留中文，資料內容維持原文', async ({ page }, info) => {
  test.setTimeout(180000)
  // Synthetic cases stay as they are. Sentences with a code, which share its line, and any other Chinese need a translation.
  const data = readFileSync(resolve(info.project.testDir, '../src/demoFetch.ts'), 'utf8')
    .split('\n').filter(line => !/Codes?: /.test(line)).join('\n')
  // Sent to on-call staff in these words, whatever the interface language.
  const sent = ['故障通報', '請登入認領', '繁體中文']
  const site = await serve(info)
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  const found = new Set<string>()
  // The Demo answers inside the page, so quiet means that nothing has been redrawn for a while.
  const settled = () => page.evaluate(() => new Promise<void>(done => {
    const end = () => { observer.disconnect(); done() }
    let timer = setTimeout(end, 250)
    const observer = new MutationObserver(() => { clearTimeout(timer); timer = setTimeout(end, 250) })
    observer.observe(document, { childList: true, subtree: true, characterData: true })
  }))
  const scan = async (name: string) => {
    await settled()
    const runs = await page.evaluate(() => {
      const texts = [document.title]
      for (const node of document.querySelectorAll('*')) {
        if (node.closest('script, style')) continue
        for (const child of node.childNodes) if (child.nodeType === Node.TEXT_NODE) texts.push(child.textContent ?? '')
        for (const key of ['aria-label', 'title', 'alt', 'placeholder', 'data-label', 'aria-description']) texts.push(node.getAttribute(key) ?? '')
        for (const pseudo of ['::before', '::after']) texts.push(getComputedStyle(node, pseudo).content)
        if (node instanceof HTMLInputElement || node instanceof HTMLTextAreaElement) texts.push(node.value)
      }
      return texts.flatMap(text => text.match(/[\u3400-\u9fff]+/g) ?? [])
    })
    for (const run of runs) if (!data.includes(run) && !sent.includes(run)) found.add(name + ': ' + run)
  }
  try {
    await page.goto(site.base + 'demo/?lang=en')
    await page.locator('#demo-identity').waitFor()
    await scan('login')
    for (const role of ['admin', 'support_lead', 'engineer', 'support']) {
      // The Demo remembers who signed in.
      await page.evaluate(() => { localStorage.clear(); sessionStorage.clear() })
      await page.goto(site.base + 'demo/?lang=en&role=' + role)
      await page.locator('#demo-identity').selectOption(role)
      await page.locator('form button[type=submit]').click()
      await page.locator('#sidebar').waitFor({ state: 'attached' })
      for (const path of ['/', '/cases', '/cases/case-1042', '/cases/case-1041', '/cases/case-1040', '/cases/new', '/incidents', '/incidents?id=inc-101', '/knowledge',
        '/statistics', '/members', '/settings', '/analysis-provider', '/log-sources', '/notifications', '/deliveries', '/audit', '/search']) {
        const name = role + ' ' + path
        await page.evaluate(to => { location.hash = '#' + to }, path)
        await settled()
        await expect(page.locator('main h1, main h2').first()).toBeVisible()
        await page.evaluate(() => { for (const item of document.querySelectorAll('details')) item.open = true })
        await scan(name)
        const tabs = page.locator('main [role=tab]')
        for (let i = 0; i < await tabs.count(); i++) {
          await tabs.nth(i).click()
          await page.evaluate(() => { for (const item of document.querySelectorAll('details')) item.open = true })
          await scan(name + ' tab ' + i)
        }
        if (path === '/knowledge' && await page.locator('.list a').count()) {
          await page.locator('.list a').first().click()
          await scan(name + ' article')
        }
      }
    }
    expect([...found]).toEqual([])
    expect(errors).toEqual([])
    // The scan itself notices a page left in Chinese.
    await page.evaluate(() => window.dogstackLocale.set('zh-TW'))
    await scan('zh-TW')
    expect(found.size).toBeGreaterThan(0)
  } finally {
    await site.close()
  }
})

test('homepage locale switches preserve embedded demo evidence, filters and draft', async ({ page }, info) => {
  const site = await serve(info)
  try {
    await page.goto(site.base + '#workbench')
    const frame = page.frameLocator('.wb-frame')
    const switches = ['zh-TW', 'zh-TW', 'en', 'en'] as const
    const switchTo = async (locale: 'en' | 'zh-TW', tab: string) => {
      const button = page.locator('.locale-btn[data-locale="' + locale + '"]:visible')
      await button.click()
      await expect(button).toHaveAttribute('aria-pressed', 'true')
      await expect(frame.locator('html')).toHaveAttribute('lang', locale)
      await expect(page.locator('#tab-' + tab)).toHaveAttribute('aria-selected', 'true')
    }
    const fault = frame.locator('.fault')
    const words = {
      'zh-TW': { list: '清單', relay: /申請系統 · 轉傳/, cited: '引用 · 申請系統' },
      en: { list: 'List', relay: /申請系統 · Relayed/, cited: 'Evidence · 申請系統' },
    }
    const list = (locale: 'en' | 'zh-TW') => fault.getByRole('button', { name: words[locale].list, exact: true })
    const relay = (locale: 'en' | 'zh-TW') => fault.getByRole('button', { name: words[locale].relay })
    await list('en').click()
    await relay('en').click()
    const evidence = fault.locator('details').filter({ hasText: 'CreateApplication' })
    const summary = evidence.locator('summary')
    await expect(frame.locator('html')).toHaveAttribute('lang', 'en')
    for (const open of [true, false]) {
      await summary.click()
      for (const locale of switches) {
        await switchTo(locale, 'case')
        await expect(list(locale)).toHaveAttribute('aria-pressed', 'true')
        await expect(relay(locale)).toHaveAttribute('aria-pressed', 'true')
        await expect(evidence).toHaveJSProperty('open', open)
        await expect(summary).toContainText(words[locale].cited)
      }
    }

    await page.locator('#tab-queue').click()
    const filter = frame.locator('[data-filter="reply"]')
    await filter.click()
    for (const locale of switches) {
      await switchTo(locale, 'queue')
      await expect(filter).toHaveAttribute('aria-pressed', 'true')
      await expect(frame.locator('#case-case-1042')).toBeVisible()
    }

    await page.locator('#role-support').click()
    await page.locator('#tab-new').click()
    const description = frame.locator('textarea').first()
    const draft = 'Synthetic locale retention 1229'
    await description.fill(draft)
    for (const locale of switches) {
      await switchTo(locale, 'new')
      await expect(page.locator('#role-support')).toHaveAttribute('aria-pressed', 'true')
      await expect(description).toHaveValue(draft)
    }
  } finally {
    await site.close()
  }
})
