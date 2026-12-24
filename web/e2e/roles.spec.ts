import { expect, test } from '@playwright/test'
import { login } from './support'

test.describe.configure({ mode: 'parallel' })

// Each page with the read that its server permission guards.
const pages: Record<string, [label: string, api?: string]> = {
  '/': ['工作台'], '/cases': ['案件中心', 'cases'], '/cases/new': ['新增報案', 'drafts'], '/incidents': ['系統異常', 'incidents'],
  '/knowledge': ['知識庫', 'knowledge'], '/statistics': ['統計', 'metrics'], '/members': ['成員管理', 'members'],
  '/analysis-provider': ['分析管道'], '/log-sources': ['日誌來源管理', 'log-sources'], '/settings': ['站點設定', 'settings'],
  '/deliveries': ['投遞紀錄', 'deliveries'], '/audit': ['稽核紀錄', 'audit'],
}
const work = ['/', '/cases/new', '/cases', '/incidents', '/knowledge', '/statistics']
// Only the leads read statistics.
const members = work.filter(path => path !== '/statistics')
const roles: Record<string, string[]> = {
  bob: members,
  carl: members,
  alice: [...work, '/settings'],
  dev: work,
  rita: ['/', '/knowledge'],
  admin: ['/', '/members', '/analysis-provider', '/log-sources', '/settings', '/deliveries', '/audit'],
}

for (const [user, allowed] of Object.entries(roles)) {
  test(`${user} 的導覽與頁面權限和伺服器一致`, async ({ page }) => {
    await login(page, 'TestRolesWorkbench', user)
    const links = page.getByRole('navigation', { name: '主要導覽' }).getByRole('link')
    await expect(links).toHaveCount(allowed.length)
    expect((await links.evaluateAll(items => items.map(item => item.getAttribute('href')!))).sort()).toEqual([...allowed].sort())
    for (const [path, [label, api]] of Object.entries(pages)) {
      const permitted = allowed.includes(path)
      if (api) {
        const status = (await page.request.get('/api/v1/' + api)).status()
        // Settings and drafts also answer roles whose screen differs; the screen must never offer more than the server.
        if (permitted) expect(status, path).not.toBe(403)
        else if (api !== 'drafts') expect(status, path).toBe(403)
      }
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 }), path).toBeVisible()
      const denied = page.getByRole('heading', { name: /^無權讀取/ })
      await expect(denied, label).toHaveCount(permitted ? 0 : 1)
    }
  })
}
