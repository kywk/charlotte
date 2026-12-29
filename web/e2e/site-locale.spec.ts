import { expect, test } from '@playwright/test'
import { resolve } from 'node:path'

// Exercise the marketing workbench as a browser, independent of the Live Demo.
test('homepage locale switch keeps evidence disclosure and synthetic draft', async ({ page }) => {
  const dir = resolve(process.env.CHARLOTTE_SITE_DIR || '../site')
  await page.route('http://localhost/**', route => {
    const path = new URL(route.request().url()).pathname
    return route.fulfill({ path: resolve(dir, path === '/' ? 'index.html' : path.slice(1)) })
  })
  await page.goto('http://localhost/')
  const en = page.locator('.locale-btn[data-locale="en"]:visible')
  const zh = page.locator('.locale-btn[data-locale="zh-TW"]:visible')
  const disclosure = page.locator('#wb-body details')
  const summary = disclosure.locator('summary')
  const reason = page.locator('#paging-reason')
  const graph = page.locator('[data-graph-mode="list"]')
  const node = page.locator('[data-select-node="app"]')
  const draft = 'Synthetic locale retention 1229'
  await graph.click()
  await node.click()
  await reason.fill(draft)
  await expect(disclosure).toHaveAttribute('open', '')
  await summary.click()
  await expect(disclosure).not.toHaveAttribute('open')
  await zh.click()
  await expect(summary).toHaveText('事件引用與反證核對')
  await expect(disclosure).not.toHaveAttribute('open')
  await expect(reason).toHaveValue(draft)
  await expect(graph).toHaveAttribute('aria-pressed', 'true')
  await expect(node).toHaveAttribute('aria-pressed', 'true')
  await zh.click() // Even re-selecting the current language must preserve state.
  await expect(disclosure).not.toHaveAttribute('open')
  await expect(reason).toHaveValue(draft)
  await summary.click()
  await en.click()
  await expect(summary).toHaveText('Event citation & counter-check')
  await expect(disclosure).toHaveAttribute('open', '')
  await expect(reason).toHaveValue(draft)
  await expect(graph).toHaveAttribute('aria-pressed', 'true')
  await expect(node).toHaveAttribute('aria-pressed', 'true')
})
