// Run from the isolated project root after building _site.
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { once } from 'node:events'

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
  for (const width of [1440, 1250, 375, 320]) {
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
    await checkWidth()
    await modes.click()
    assert.equal(await modes.getAttribute('aria-pressed'), 'true')
    await page.locator('#role-support').click()
    await modes.waitFor({ state: 'hidden' })
    await page.locator('#role-engineer').click()
    await modes.waitFor()
    for (const locale of ['en', 'zh-TW']) {
      if (width <= 1240) await page.locator('#nav-toggle').click()
      await page.locator('.locale-btn[data-locale="' + locale + '"]:visible').click()
      if (width <= 1240) await page.keyboard.press('Escape')
      await frame.locator('html[lang="' + locale + '"]').waitFor()
      const sizes = await page.evaluate(() => {
        const element = selector => document.querySelector(selector)
        const style = selector => getComputedStyle(element(selector))
        const left = selector => element(selector).getBoundingClientRect().left
        const fonts = ['body', '.brand', '.locale-btn', '.btn', 'h1', '.hero-lead', 'h2', 'h3', '.wb-hint', 'code', '[role=tab]']
        return [document.documentElement.scrollWidth, left('h1'), left('h2'), style('.header-inner').height,
          style('.brand img').width, style('.brand img').height, style('.container').width,
          ...fonts.map(selector => [parseFloat(style(selector).fontSize), style(selector).fontWeight])]
      })
      const edge = Math.max(24, (width - 1280) / 2)
      assert.deepEqual(sizes, [width, edge, edge, '64px', '34px', '34px', (width - 2 * edge) + 'px',
        [14,'400'], [20,'750'], [12,'600'], [14,'600'], [Math.min(42.4, Math.max(28, 19.2 + width * .02)),'700'],
        [15.68,'400'], [Math.min(27.2, Math.max(20.8, 16.8 + width * .009)),'700'], [16,'700'], [12,'400'], [13,'400'], [14.4,'600']])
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
