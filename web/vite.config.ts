import { readdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { brotliCompress, gzip } from 'node:zlib'
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import { locales } from './scripts/locales'

// Compressed once at build time. The server only picks the file that a browser accepts.
function pack(): Plugin {
  let dir = ''
  return {
    name: 'charlotte-pack',
    apply: 'build',
    configResolved(config) { dir = config.build.outDir },
    async closeBundle() {
      const names = (await readdir(dir, { recursive: true })).filter(name => /\.(js|css|html|svg|json)$/.test(name))
      await Promise.all(names.map(async name => {
        const path = join(dir, name)
        const body = await readFile(path)
        for (const [suffix, packed] of [
          ['.br', await promisify(brotliCompress)(body)], ['.gz', await promisify(gzip)(body, { level: 9 })],
        ] as const) if (packed.length < body.length) await writeFile(path + suffix, packed)
      }))
    },
  }
}

export default defineConfig({
  plugins: [vue(), locales(), pack()],
  build: {
    // The content security policy allows files from this origin, not data: URLs.
    assetsInlineLimit: 0,
    // The framework and UI library change far less often than the workbench, so a release keeps them cached.
    rollupOptions: {
      output: {
        manualChunks: id => {
          if (/node_modules\/(@vue|vue|vue-router|pinia)\//.test(id)) return 'vue'
          if (/node_modules\/(element-plus|@element-plus)\//.test(id)) return 'element-plus'
          return undefined
        },
      },
    },
  },
  server: {
    proxy: { '/api': process.env.CHARLOTTE_PROXY || 'http://127.0.0.1:8080' },
  },
})
