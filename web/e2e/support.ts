import { expect, type Browser, type Page } from '@playwright/test'

export async function login(page: Page, tenant: string, username: string) {
  const password = process.env.DEMO_PASSWORD
  if (!process.env.BASE_URL || !password) throw new Error('請設定 BASE_URL 與 DEMO_PASSWORD')
  await page.goto('/')
  await page.getByLabel('租戶代碼').fill(tenant)
  await page.getByLabel('帳號', { exact: true }).fill(username)
  await page.getByLabel('密碼', { exact: true }).fill(password)
  await page.getByRole('button', { name: '本機登入' }).click()
  await expect(page.getByRole('heading', { name: '工作台', exact: true })).toBeVisible()
}

/** Opens a tab of the page, as a person does before working in it. */
export async function tab(page: Page, name: string) {
  const button = page.getByRole('tab', { name, exact: true })
  await button.click()
  await expect(button).toHaveAttribute('aria-selected', 'true')
}

export async function as(browser: Browser, tenant: string, username: string) {
  const page = await (await browser.newContext()).newPage()
  await login(page, tenant, username)
  return page
}

/** Checks for sideways scrolling and, with SCREENSHOTS set to a directory, saves every size and theme. */
export async function shots(page: Page, name: string) {
  const dir = process.env.SCREENSHOTS
  // A constructed sheet, because the content security policy refuses inline styles.
  await page.evaluate(() => {
    const sheet = new CSSStyleSheet()
    sheet.replaceSync('* { transition: none !important }')
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
  })
  for (const [size, width, height] of [['wide', 1280, 900], ['narrow', 390, 844]] as const) {
    await page.setViewportSize({ width, height })
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth), name + ' ' + size).toBeLessThanOrEqual(0)
    for (const dark of dir ? [false, true] : []) {
      await page.evaluate(on => document.documentElement.classList.toggle('dark', on), dark)
      await page.screenshot({ path: `${dir}/${name}-${size}-${dark ? 'dark' : 'light'}.png`, fullPage: true })
    }
  }
  await page.evaluate(() => document.documentElement.classList.remove('dark'))
  await page.setViewportSize({ width: 1280, height: 900 })
}
