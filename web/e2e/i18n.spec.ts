import { expect, test } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { cpSync, readdirSync, readFileSync, symlinkSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { dir, load, manifest, ready } from './locales'
import { mergeLabels, said, saidAll, setLocale, t, useMessage } from '../src/i18n'
import type { Message, Pack } from '../src/i18n/dogstack-i18n.js'

const texts = (message: Message) => typeof message === 'string' ? [message] : Object.values(message)

test.beforeAll(() => ready)
test.afterEach(() => setLocale(manifest.default))

test('各語言的檔案、鍵、代入欄位、複數與後端代碼一致', () => {
  execFileSync('npm', ['run', 'check:i18n'], { cwd: resolve(dir, '..') })
})

test('英文文案沒有殘留中文或全形標點', () => {
  const left = Object.entries(load('en')).flatMap(([file, entries]) => Object.entries(entries)
    .filter(([, message]) => /[\u3000-\u303f\u3400-\u9fff\uff00-\uffef]/.test(texts(message).join(''))).map(([key]) => file + '.' + key))
  expect(left).toEqual([])
})

test('代入數值並依數量選擇單複數', async () => {
  expect(t('find.title', { words: 'E-17' })).toBe('搜尋「E-17」')
  expect(t('common.revision', { n: '{n}' })).toBe('第 {n} 版')
  await setLocale('en')
  expect(t('knowledge.count', { count: 1 })).toBe('1 article')
  expect(t('knowledge.count', { count: 0 })).toBe('0 articles')
  expect(t('knowledge.count', { count: 12 })).toBe('12 articles')
  expect(t('metrics.times', { count: 1234 })).toBe('1,234 times')
})

test('後端句子依代碼翻譯，沒有代碼或譯文時顯示原文', async () => {
  const original = '未知服務：部署尚無正式快照。'
  expect(said(original, 'version_no_snapshot', { service: '' })).toBe(original)
  await setLocale('en')
  expect(said(original, 'version_no_snapshot', { service: '' })).toBe('Unknown service: the deployment has no official snapshot yet.')
  expect(said('{number} 舊句', undefined, { number: '7' })).toBe('{number} 舊句')
  expect(said('原文', 'not_translated_yet')).toBe('原文')
  expect(saidAll(['舊缺口', '呼叫數達上限'], [{ code: '' }, { code: 'gap_call_limit' }])).toEqual(['舊缺口', 'Call limit reached'])
  expect(saidAll(['舊缺口'])).toEqual(['舊缺口'])
  expect(saidAll()).toEqual([])
})

test('訊息可接續前一則，標籤合併後仍逐次讀取', () => {
  const message = useMessage()
  message.value = 'a'
  message.value = before => before + 'b'
  message.value = before => before + 'c'
  expect(message.value).toBe('abc')
  message.value = ''
  expect(message.value).toBe('')

  let word = 'one'
  const labels = mergeLabels({ get first() { return word } }, { second: 'x' })
  word = 'two'
  expect({ ...labels }).toEqual({ first: 'two', second: 'x' })
})

// The two steps of a new language: a folder of texts, and its name in the manifest and in the pages.
function pseudo(folder: string) {
  const list = join(folder, 'manifest.json')
  const listed = JSON.parse(readFileSync(list, 'utf8'))
  listed.locales.push({ tag: 'en-XA', name: 'Pseudo' })
  writeFileSync(list, JSON.stringify(listed))
  cpSync(join(folder, 'en'), join(folder, 'en-XA'), { recursive: true })
  const mark = (message: Message): Message => typeof message === 'string' ? `[${message}]`
    : Object.fromEntries(Object.entries(message).map(([form, text]) => [form, `[${text}]`])) as Message
  for (const name of readdirSync(join(folder, 'en-XA'))) {
    const path = join(folder, 'en-XA', name)
    const entries: Pack[string] = JSON.parse(readFileSync(path, 'utf8'))
    writeFileSync(path, JSON.stringify(Object.fromEntries(Object.entries(entries).map(([key, message]) => [key, mark(message)]))))
  }
}

test('只加資料就多一種語言，載入失敗時留在原語言並可重試', async ({ page }, info) => {
  test.setTimeout(180000)
  const root = info.outputPath('copy')
  const repo = resolve(dir, '../..')
  for (const part of ['site', 'scripts']) cpSync(join(repo, part), join(root, part), { recursive: true })
  for (const part of ['src', 'scripts', 'public', 'locales', 'locales.codes.json', 'demo.html', 'index.html', 'package.json', 'tsconfig.json', 'vite.demo.config.ts']) {
    cpSync(join(repo, 'web', part), join(root, 'web', part), { recursive: true })
  }
  symlinkSync(join(repo, 'web/node_modules'), join(root, 'web/node_modules'))
  pseudo(join(root, 'web/locales'))
  pseudo(join(root, 'site/locales'))
  for (const name of ['demo.html', 'index.html']) {
    const path = join(root, 'web', name)
    writeFileSync(path, readFileSync(path, 'utf8').replace(/data-locales="([^"]*)"/, 'data-locales="$1 en-XA"'))
  }
  const outDir = join(root, '_site')
  execFileSync(process.execPath, [join(root, 'scripts/site/build.mjs'), '--out', outDir])
  const { preview } = await import('vite')
  const server = await preview({ configFile: false, build: { outDir }, preview: { host: '127.0.0.1', port: 0 } })
  try {
    const base = server.resolvedUrls!.local[0]!
    const packs: string[] = []
    page.on('request', request => { if (/locale-.*\.json/.test(request.url())) packs.push(request.url()) })
    await page.goto(base + 'demo/')
    await page.locator('.ds-prefs-button').click()
    const choices = page.locator('.ds-pref').nth(1).getByRole('button')
    await expect(choices).toHaveText(['繁體中文', 'English', 'Pseudo'])
    expect(packs).toEqual([])

    await page.route(/locale-en-XA.*\.json/, route => route.abort())
    await choices.nth(2).click()
    const alert = page.getByRole('alert').filter({ hasText: '無法載入「Pseudo」' })
    await expect(alert).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-TW')
    await expect(page.locator('.login h1')).toHaveText(t('login.heading'))
    await page.unroute(/locale-en-XA.*\.json/)
    await alert.getByRole('button').click()
    await expect(alert).toHaveCount(0)
    await expect(page.locator('html')).toHaveAttribute('lang', 'en-XA')
    const heading = load('en').login!.heading as string
    await expect(page.locator('.login h1')).toHaveText(`[${heading}]`)

    // A saved language whose pack is missing at the start.
    await page.route(/locale-en-XA.*\.json/, route => route.abort())
    await page.reload()
    await expect(alert).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-TW')

    await page.unroute(/locale-en-XA.*\.json/)
    await page.goto(base)
    await page.locator('.locale-btn:visible').filter({ hasText: 'Pseudo' }).click()
    await expect(page.locator('html')).toHaveAttribute('lang', 'en-XA')
    await expect(page.locator('h1')).toHaveText(/^\[.*\]$/)
    await expect(page.frameLocator('.wb-frame').locator('html')).toHaveAttribute('lang', 'en-XA')
    await page.reload()
    await expect(page.locator('h1')).toHaveText(/^\[.*\]$/)
  } finally {
    await new Promise<void>(done => server.httpServer.close(() => done()))
  }
})
