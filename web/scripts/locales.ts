import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Plugin } from 'vite'

const id = 'virtual:locales'

/**
 * Serves locales/ to the app. The default language ships inside the main script, every other one as a
 * single JSON file. manifest.json lists the languages, so a new one needs data and no code.
 */
export function locales(): Plugin {
  const dir = fileURLToPath(new URL('../locales', import.meta.url))
  const json = (path: string) => JSON.parse(readFileSync(join(dir, path), 'utf8'))
  const pack = (tag: string) => JSON.stringify(Object.fromEntries(readdirSync(join(dir, tag)).filter(name => name.endsWith('.json')).sort()
    .map(name => [name.slice(0, -5), json(join(tag, name))])))
  const manifest = () => json('manifest.json') as { default: string; locales: { tag: string }[] }
  let served = false
  return {
    name: 'charlotte-locales',
    configResolved(config) { served = config.command === 'serve' },
    configureServer(server) {
      server.middlewares.use('/@locales/', (request, response, next) => {
        const tag = request.url!.slice(1, -'.json'.length)
        if (!manifest().locales.some(locale => locale.tag === tag)) return next()
        response.setHeader('Content-Type', 'application/json')
        response.end(pack(tag))
      })
    },
    resolveId: source => source === id ? '\0' + id : undefined,
    load(source) {
      if (source !== '\0' + id) return
      const listed = manifest()
      const urls = listed.locales.filter(({ tag }) => tag !== listed.default).map(({ tag }) => JSON.stringify(tag) + ': ' + (served
        ? JSON.stringify(`/@locales/${tag}.json`)
        : 'import.meta.ROLLUP_FILE_URL_' + this.emitFile({ type: 'asset', name: `locale-${tag}.json`, source: pack(tag) })))
      return `export const manifest = ${JSON.stringify(listed)}
export const initial = { tag: manifest.default, pack: JSON.parse(${JSON.stringify(pack(listed.default))}) }
const urls = { ${urls.join(', ')} }
export async function load(tag) {
  const response = await fetch(urls[tag])
  if (!response.ok) throw new Error('Language pack ' + tag + ': ' + response.status)
  return response.json()
}`
    },
  }
}
