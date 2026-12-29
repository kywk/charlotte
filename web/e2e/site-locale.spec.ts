import { expect, test } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { resolve } from 'node:path'

test('homepage locale switches preserve embedded demo evidence, filters and draft', async ({ page }, info) => {
  // A standalone run builds into this test's private output, never into a supplied directory.
  const supplied = process.env.CHARLOTTE_SITE_DIR
  const outDir = supplied ? resolve(supplied) : info.outputPath('site')
  if (!supplied) {
    execFileSync(process.execPath, [resolve(info.project.testDir, '../../scripts/site/build.mjs'), '--out', outDir])
  }
  expect(existsSync(resolve(outDir, 'demo/index.html')), 'Use an assembled site with the Demo').toBe(true)
  const { preview } = await import('vite')
  const server = await preview({ configFile: false, build: { outDir }, preview: { host: '127.0.0.1', port: 0 } })
  try {
    await page.goto(server.resolvedUrls!.local[0] + '#workbench')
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
    const list = fault.getByRole('button', { name: '清單', exact: true })
    const relay = fault.getByRole('button', { name: /申請系統 · 轉傳/ })
    await list.click()
    await relay.click()
    const evidence = fault.locator('details').filter({ hasText: 'CreateApplication' })
    const summary = evidence.locator('summary')
    await expect(frame.locator('html')).toHaveAttribute('lang', 'en')
    for (const open of [true, false]) {
      await summary.click()
      for (const locale of switches) {
        await switchTo(locale, 'case')
        await expect(list).toHaveAttribute('aria-pressed', 'true')
        await expect(relay).toHaveAttribute('aria-pressed', 'true')
        await expect(evidence).toHaveJSProperty('open', open)
        await expect(summary).toContainText('引用 · 申請系統')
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
    await new Promise<void>(resolve => server.httpServer.close(() => resolve()))
  }
})
