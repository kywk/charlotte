import { readdirSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { connect } from '../src/i18n'
import type { Manifest, Pack } from '../src/i18n/dogstack-i18n.js'

export const dir = resolve(import.meta.dirname, '../locales')
const json = (...path: string[]) => JSON.parse(readFileSync(join(dir, ...path), 'utf8'))
export const manifest: Manifest = json('manifest.json')
export const load = (tag: string): Pack => Object.fromEntries(readdirSync(join(dir, tag)).map(name => [name.slice(0, -5), json(tag, name)]))

/** Unit specs import this before anything that reads a label. In the app the build supplies the packs. */
export const ready = connect({ manifest, load, initial: { tag: manifest.default, pack: load(manifest.default) } })
