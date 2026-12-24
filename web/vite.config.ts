import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  // The content security policy allows files from this origin, not data: URLs.
  build: { assetsInlineLimit: 0 },
  server: {
    proxy: { '/api': process.env.CHARLOTTE_PROXY || 'http://127.0.0.1:8080' },
  },
})
