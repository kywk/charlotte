// Run from the isolated project root after building _site.
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { once } from 'node:events'

const html = readFileSync('_site/index.html', 'utf8')
for (const file of ['styles.css', 'frame.css', 'app.js']) {
  const asset = readFileSync('_site/' + file)
  assert.deepEqual(asset, readFileSync('site/' + file))
  const hash = createHash('sha256').update(asset).digest('hex').slice(0, 16)
  assert.ok(html.includes(`"./${file}?v=${hash}"`))
}
assert.ok(html.indexOf('styles.css?') < html.indexOf('frame.css?'))
assert.doesNotMatch(readFileSync('_site/styles.css', 'utf8'),
  /(?:font-smoothing|font-synthesis[\w-]*|text-rendering|font-family)\s*:/i)

async function checkDemo(browser, base, role) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce', colorScheme: 'light' })
  page.setDefaultTimeout(6000)
  await page.goto(base + 'demo/')
  await page.locator('#demo-identity').selectOption(role)
  await page.locator('form button[type=submit]').click()
  await page.locator('#case-case-1042').waitFor()
  const toggle = page.locator('header .toggle')
  const more = page.locator('#sidebar .more')
  const popup = page.locator('#extra')
  const capture = async name => {
    if (process.env.SCREENSHOTS && role === 'admin') {
      await page.screenshot({ path: process.env.SCREENSHOTS + '/' + name + '.png' })
    }
  }
  const links = async parent => page.locator(parent + ' a').evaluateAll(nodes => nodes.map(a => a.hash))
  const nav = await links('#sidebar nav')
  assert.equal(nav.includes('#/members'), role === 'admin')
  assert.equal(nav.includes('#/statistics'), role !== 'support')
  assert.equal(nav.includes('#/settings'), role === 'support_lead' || role === 'admin')
  await capture('open')
  for (const expanded of [true, false]) {
    const width = expanded ? 248 : 68
    assert.equal((await page.locator('#sidebar').boundingBox()).width, width)
    assert.equal(await toggle.getAttribute('aria-expanded'), String(expanded))
    assert.deepEqual(await toggle.boundingBox(), { x: width + 20, y: 14, width: 36, height: 36 })
    assert.ok(await page.locator('header').getByRole('button', { name: expanded ? '收合側欄' : '展開側欄', exact: true }).count())
    const icon = toggle.locator('svg')
    assert.deepEqual(await icon.boundingBox(), { x: width + 27, y: 21, width: 22, height: 22 })
    assert.equal(await icon.getAttribute('viewBox'), '0 0 24 24')
    assert.equal(await icon.getAttribute('stroke-width'), '1.8')
    assert.ok((await icon.locator('path').getAttribute('d')).endsWith(expanded ? 'm6-12-3 3 3 3' : 'm4-12 3 3-3 3'))
    if (!expanded) {
      await page.locator('#sidebar .brand').hover()
      await page.locator('#sidebar .brand span').waitFor()
      await page.mouse.move(700, 30)
      await capture('collapsed')
    }
    await more.press('Enter')
    await popup.waitFor()
    assert.deepEqual((await links('#extra')).filter(hash => hash !== '#/notifications'), nav.filter(hash => hash !== '#/cases/new'))
    const box = await popup.boundingBox()
    assert.ok(box.y >= 0 && box.y + box.height <= 900)
    if (expanded) {
      assert.equal(box.x, 14)
      assert.equal(box.width, 220)
      await capture('menu')
    } else assert.ok(box.x >= width && box.x + box.width <= 1440)
    assert.equal(await popup.evaluate(el => el.scrollWidth - el.clientWidth), 0)
    if (expanded) {
      await page.keyboard.press('Escape')
      assert.ok(await more.evaluate(el => el === document.activeElement))
      await toggle.press('Space')
    } else await page.locator('header strong').click()
    await popup.waitFor({ state: 'hidden' })
  }
  await page.setViewportSize({ width: 390, height: 400 })
  await page.locator('header .intake').waitFor()
  await toggle.press('Enter')
  await page.locator('#sidebar.drawer .brand:focus').waitFor()
  await page.keyboard.press('Shift+Tab')
  await page.keyboard.press('Enter')
  await popup.waitFor()
  assert.ok(await popup.evaluate(el => el.scrollHeight > el.clientHeight && el.scrollWidth === el.clientWidth))
  await popup.locator('.signout').focus()
  assert.ok(await popup.evaluate(el => el.scrollTop > 0))
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await page.locator('header .toggle:focus').waitFor()
  console.log('Demo', role, 'OK')
  await page.close()
}

async function checkTypography(page) {
  const actual = await page.evaluate(async () => {
    await document.fonts.ready
    const style = selector => getComputedStyle(document.querySelector(selector))
    const native = (el, checkFamily = true) => {
      const s = getComputedStyle(el)
      return (!checkFamily || s.fontFamily === style('body').fontFamily) &&
        s.fontSynthesis === 'weight style small-caps' && s.textRendering === 'auto' &&
        s.webkitFontSmoothing === 'auto' && s.fontVariantNumeric === 'normal'
    }
    // Exercise the shared form rules even when the homepage only has buttons.
    const probe = document.createElement('div')
    probe.hidden = true
    probe.innerHTML = '<input><select></select><textarea></textarea>'
    document.body.append(probe)
    const overrides = [...document.querySelectorAll('body, header *, button, input, select, textarea')]
      .filter(el => !native(el)).map(el => el.outerHTML.slice(0, 80))
    probe.remove()
    const selectors = ['.frame-brand', '.frame-links a', '.header-repo-link', '.locale-btn', '[role=tab]']
    return {
      family: style('body').fontFamily,
      rootNative: native(document.documentElement, false),
      overrides,
      metrics: selectors.map(selector => {
        const s = style(selector)
        return [s.fontSize, s.fontWeight, s.lineHeight, s.letterSpacing]
      }),
      repo: [...document.querySelectorAll('.header-repo-link')].map(a =>
        a.matches(':has(> svg:first-child + span:last-child)') && a.querySelectorAll('svg').length === 1 &&
        getComputedStyle(a, '::after').content === 'none'),
      icons: [...document.querySelectorAll('header a svg')].every(icon => {
        const s = getComputedStyle(icon)
        return s.width === '18px' && s.height === '18px' && s.margin === '0px'
      }),
    }
  })
  const link = ['14px', '600', '22.4px', 'normal']
  assert.deepEqual(actual, {
    family: 'Inter, "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", system-ui, sans-serif',
    rootNative: true,
    overrides: [],
    metrics: [['20px', '700', '32px', '-0.5px'], link, link,
      ['12px', '600', '19.2px', 'normal'], ['14.4px', '600', '23.04px', 'normal']],
    repo: [true, true],
    icons: true,
  })
}

const require = createRequire(new URL('../../web/package.json', import.meta.url))
const { chromium } = require('@playwright/test')
const { preview } = await import(require.resolve('vite'))
const server = await preview({
  configFile: false, build: { outDir: '_site' }, preview: { host: '127.0.0.1', port: 0 },
})
let browser
try {
  browser = await chromium.launch({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL })
  const base = server.resolvedUrls.local[0]
  for (const role of ['admin', 'support', 'support_lead', 'engineer']) await checkDemo(browser, base, role)
  for (const width of [1440, 1280, 1279, 901, 900, 375, 320]) {
    const page = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: 'reduce' })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    page.setDefaultTimeout(6000)
    await page.goto(base + '#workbench')
    const frame = page.frameLocator('.wb-frame')
    const modes = frame.getByRole('button', { name: '3D', exact: true })
    const checkWidth = async () => {
      const overflow = await frame.locator('html').evaluate(el => el.scrollWidth - el.clientWidth)
      assert.equal(overflow, 0, 'Frame overflow at ' + width + 'px by ' + overflow + 'px')
    }
    await modes.waitFor()
    assert.equal(await frame.locator('#sidebar, header .toggle').count(), 0)
    await checkWidth()
    await modes.click()
    assert.equal(await modes.getAttribute('aria-pressed'), 'true')
    await page.locator('#role-support').click()
    await modes.waitFor({ state: 'hidden' })
    await page.locator('#role-engineer').click()
    await modes.waitFor()
    for (const locale of ['en', 'zh-TW']) {
      if (width < 1280) await page.locator('#nav-toggle').click()
      await page.locator('.locale-btn[data-locale="' + locale + '"]:visible').click()
      await checkTypography(page)
      const theme = page.locator('[data-theme-toggle]:visible')
      const before = await theme.getAttribute('aria-label')
      await theme.click()
      assert.notEqual(await theme.getAttribute('aria-label'), before)
      assert.equal(await page.locator('.header-demo-link:visible, .header-repo-link:visible').count(), 2)
      if (width < 1280) {
        await page.keyboard.press('Escape')
        assert.ok(await page.locator('#nav-toggle:focus[aria-expanded=false]').count())
      }
      await frame.locator('html[lang="' + locale + '"]').waitFor()
      const documents = await page.locator('[data-i18n-href]').evaluateAll(nodes =>
        nodes.map(node => [node.dataset.i18nHref.slice('link.'.length), node.href]))
      assert.deepEqual(Object.fromEntries(documents),
        JSON.parse(readFileSync('site/locales/' + locale + '/link.json', 'utf8')))
      const edge = Math.max(24, (width - 1280) / 2)
      const bounds = await page.locator('.site-frame').evaluateAll(nodes =>
        nodes.map(node => [node.getBoundingClientRect().left, node.getBoundingClientRect().right]))
      assert.deepEqual(bounds, Array(7).fill([edge, width - edge]))
      assert.equal(await page.locator('.site-frame .site-frame').count(), 0)
      assert.equal(await page.locator('.frame-bar > .frame-brand:first-child + .frame-links + .frame-actions + .frame-toggle:last-child').count(), 1)
      assert.equal(await page.locator('.frame-toggle').isVisible(), width < 1280)
      const right = await page.locator('.frame-bar > :visible').last().boundingBox()
      assert.equal(right.x + right.width, width - edge)
      const visual = await page.locator('.hero-visual').boundingBox()
      const content = width - 2 * edge
      assert.ok(Math.abs(visual.x + visual.width - (width - edge)) < .02)
      assert.ok(Math.abs(visual.width - (width <= 900 ? content : (content - 48) * .45)) < .02)
      const sizes = await page.evaluate(() => {
        const element = selector => document.querySelector(selector)
        const style = selector => getComputedStyle(element(selector))
        const left = selector => element(selector).getBoundingClientRect().left
        const fonts = ['body', '.frame-brand', '.locale-btn', '.btn', 'h1', '.hero-lead', 'h2', 'h3', '.wb-hint', 'code', '[role=tab]']
        return [document.documentElement.scrollWidth, left('h1'), left('h2'), style('.frame-bar').height,
          style('.frame-brand img').width, style('.frame-brand img').height, style('.site-frame').width,
          ...fonts.map(selector => [parseFloat(style(selector).fontSize), style(selector).fontWeight])]
      })
      assert.deepEqual(sizes, [width, edge, edge, '64px', '34px', '34px', (width - 2 * edge) + 'px',
        [14,'400'], [20,'700'], [12,'600'], [14,'600'], [Math.min(42.4, Math.max(28, +(19.2 + width * .02).toFixed(4))),'700'],
        [15.68,'400'], [Math.min(27.2, Math.max(20.8, +(16.8 + width * .009).toFixed(4))),'700'], [16,'700'], [12,'400'], [13,'400'], [14.4,'600']])
      await page.locator('#tab-case').focus()
      await page.keyboard.press('ArrowRight')
      await frame.locator('[data-filter]').first().waitFor()
      assert.equal(await frame.locator('[data-filter]').count(), 7)
      await frame.locator('#case-case-1042').waitFor()
      await checkWidth()
      await page.keyboard.press('End')
      const description = frame.locator('textarea').first()
      await description.waitFor()
      await checkWidth()
      if (locale === 'en') await description.fill('Synthetic E-17')
      else assert.equal(await description.inputValue(), 'Synthetic E-17')
      await page.locator('#tab-new').focus()
      await page.keyboard.press('ArrowLeft')
      await frame.locator('[data-filter]').first().waitFor()
      await page.keyboard.press('Home')
      await modes.waitFor()
      assert.equal(await page.locator('[role=tab][aria-selected=true]:focus').getAttribute('id'), 'tab-case')
      console.log(width, locale, 'hero left', edge, 'OK')
    }
    await page.locator('#tab-queue').click()
    await frame.locator('#case-case-1042').click()
    await modes.waitFor()
    assert.equal(await page.locator('#tab-case').getAttribute('aria-selected'), 'true')
    await page.locator('#workbench a[href="./demo/"]').click()
    await page.locator('#demo-identity').waitFor()
    assert.deepEqual(errors, [])
    await page.close()
  }
} finally {
  await browser?.close()
  server.httpServer.close()
  await once(server.httpServer, 'close')
}
