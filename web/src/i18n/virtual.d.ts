declare module 'virtual:locales' {
  import type { Manifest, Pack } from './dogstack-i18n.js'
  export const manifest: Manifest
  export const initial: { tag: string; pack: Pack }
  export function load(tag: string): Promise<Pack>
}
