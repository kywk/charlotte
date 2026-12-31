// Drives the embedded workbench in a real browser for deploy/smoke.sh.
//   node deploy/smoke.mjs file|trace|restored|blocked <state directory>
import { readFile, writeFile } from 'node:fs/promises'
import { createRequire } from 'node:module'

const { chromium, expect } = createRequire(new URL('../web/package.json', import.meta.url))('@playwright/test')
const [step, dir] = process.argv.slice(2)
const { BASE_URL: baseURL, SMOKE_PASSWORD: password } = process.env
if (!['file', 'trace', 'restored', 'blocked'].includes(step) || !dir || !baseURL || !password) throw new Error('set BASE_URL and SMOKE_PASSWORD')

const session = dir + '/session.json'
const receipt = dir + '/case.json'
const browser = await chromium.launch({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL })
const problems = []
try {
  const context = await browser.newContext({ baseURL, storageState: ['trace', 'blocked'].includes(step) ? session : undefined })
  await context.exposeBinding('blocked', (_, what) => { problems.push(what) })
  await context.addInitScript(() => addEventListener('securitypolicyviolation',
    e => window.blocked(`blocked by policy: ${e.effectiveDirective} ${e.blockedURI}`)))
  const page = await context.newPage()
  page.on('pageerror', error => problems.push(String(error)))
  page.on('request', request => {
    if (!['blob:', new URL(baseURL).protocol].includes(new URL(request.url()).protocol) ||
      request.url().startsWith('http') && new URL(request.url()).origin !== new URL(baseURL).origin) {
      problems.push('request left the origin: ' + new URL(request.url()).origin)
    }
  })
  await page.goto('/')

  // Sessions survive a restart, but never a restore.
  if (!['trace', 'blocked'].includes(step)) {
    await page.getByLabel('租戶代碼').fill('smoke')
    await page.getByLabel('帳號', { exact: true }).fill('alex')
    await page.getByLabel('密碼', { exact: true }).fill(password)
    await page.getByRole('button', { name: '本機登入' }).click()
    await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
  }
  if (step === 'file') {
    await page.getByRole('link', { name: '新增報案' }).click()
    const description = '合成安裝驗收　送出申請後逾時'
    await page.getByLabel('操作描述').fill(description)
    await page.getByLabel('完整追蹤碼').fill('smoke-synthetic-trace')
    await page.getByLabel('選擇檔案').setInputFiles({ name: 'smoke.txt', mimeType: 'text/plain', buffer: Buffer.from('synthetic\n') })
    await expect(page.getByText('附件上傳中，完成後即可受理。')).toHaveCount(0)
    await expect(page.getByText('smoke.txt').first()).toBeVisible()
    await page.getByRole('button', { name: '受理並調查' }).click()
    const link = page.getByRole('heading', { name: /已受理/ }).getByRole('link')
    await writeFile(receipt, JSON.stringify({ description, number: await link.innerText(), path: await link.getAttribute('href') }))
    await link.click()
    await context.storageState({ path: session })
  }

  if (step === 'blocked') {
    await page.getByRole('link', { name: '新增報案' }).click()
    await page.getByLabel('操作描述').fill('合成掃描驗收')
    // The harmless EICAR test file. It is joined here, so no scanner reports this script.
    const eicar = ['X5O!P%@AP[4\\PZX54(P^)7CC)7}$', 'EICAR-STANDARD-', 'ANTIVIRUS-TEST-FILE!$H+H*'].join('')
    await page.getByLabel('選擇檔案').setInputFiles({ name: 'eicar.txt', mimeType: 'text/plain', buffer: Buffer.from(eicar) })
    await expect(page.getByRole('listitem').filter({ hasText: 'eicar.txt' }).getByText('已封鎖', { exact: true })).toBeVisible({ timeout: 60000 })
  }

  // The same session and case have to survive a restart.
  const filed = JSON.parse(await readFile(receipt, 'utf8'))
  await page.goto(filed.path)
  await expect(page.getByRole('heading', { name: filed.description })).toBeVisible()
  await expect(page.getByText(filed.number).first()).toBeVisible()
  // No log source is configured, so only a finished worker job shows this.
  await expect(page.getByText('資料不足').first()).toBeVisible({ timeout: 30000 })
  await page.getByRole('tab', { name: '附件與歷程' }).click()
  // The API can only return the file once the worker has read it from the same store.
  const saved = page.waitForEvent('download', { timeout: 30000 })
  await page.getByRole('button', { name: '下載 smoke.txt' }).click({ timeout: 30000 })
  if (await readFile(await (await saved).path(), 'utf8') !== 'synthetic\n') throw new Error('the attachment changed')

  if (step === 'file') {
    for (const path of ['/', '/cases', '/cases/new', '/incidents', '/knowledge', '/notifications', '/statistics',
      '/settings', '/deliveries', '/audit', '/members', '/analysis-provider', '/log-sources']) {
      await page.goto(path)
      await page.waitForLoadState('networkidle')
      await expect(page.getByRole('heading').first()).toBeVisible()
      if (new URL(page.url()).pathname !== path) throw new Error(path + ' was redirected')
    }
  }
  if (problems.length) throw new Error([...new Set(problems)].join('\n'))
  console.log(`${step}: passed`)
} finally {
  await browser.close()
}
