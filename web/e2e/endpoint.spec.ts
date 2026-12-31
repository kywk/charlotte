import { expect, test } from '@playwright/test'
import './locales'
import { validEndpoint } from '../src/endpoint'

test('validEndpoint 僅允許 https 或本機 http，並拒絕認證資訊、查詢字串與片段', () => {
  expect(validEndpoint('https://logs.example.internal/es')).toBe(true)
  expect(validEndpoint('http://localhost:9200')).toBe(true)
  expect(validEndpoint('http://127.0.0.1:9200/api')).toBe(true)
  expect(validEndpoint('http://[::1]:9200')).toBe(true)

  expect(validEndpoint('http://logs.example.internal')).toBe(false)
  expect(validEndpoint('https://user:pass@logs.example.internal')).toBe(false)
  expect(validEndpoint('https://logs.example.internal?token=1')).toBe(false)
  expect(validEndpoint('https://logs.example.internal#frag')).toBe(false)
  expect(validEndpoint('ftp://logs.example.internal')).toBe(false)
  expect(validEndpoint('not-a-url')).toBe(false)
})
