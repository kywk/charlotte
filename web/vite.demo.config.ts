import { resolve } from 'node:path'
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import { locales } from './scripts/locales'

function demoRewrite(): Plugin {
  return {
    name: 'charlotte-demo-rewrite',
    enforce: 'pre',
    transform(code, id) {
      const normalized = id.replaceAll('\\', '/')
      if (normalized.endsWith('/src/router.ts')) {
        return code.replaceAll('createWebHistory', 'createWebHashHistory')
      }
      return null
    },
    renderChunk(code) {
      if (!code.includes('/brand/')) return null
      return code.replaceAll('"/brand/', '"./brand/').replaceAll("'/brand/", "'./brand/")
    },
  }
}

export default defineConfig({
  base: './',
  plugins: [demoRewrite(), vue(), locales()],
  define: {
    'import.meta.env.VITE_DEMO_MODE': JSON.stringify('1'),
  },
  build: {
    outDir: 'dist/demo',
    emptyOutDir: true,
    assetsInlineLimit: 0,
    rollupOptions: {
      input: resolve(__dirname, 'demo.html'),
      output: {
        manualChunks: id => {
          if (/node_modules\/(@vue|vue|vue-router|pinia)\//.test(id)) return 'vue'
          if (/node_modules\/(element-plus|@element-plus)\//.test(id)) return 'element-plus'
          return undefined
        },
      },
    },
  },
})
