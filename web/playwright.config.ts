import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  outputDir: '../.local/ch21/playwright',
  timeout: 60000,
  use: {
    baseURL: process.env.BASE_URL,
    channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL,
  },
})
