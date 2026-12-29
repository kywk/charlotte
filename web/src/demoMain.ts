import { createApp } from 'vue'
import { createPinia } from 'pinia'
import 'element-plus/theme-chalk/base.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import 'element-plus/theme-chalk/el-button.css'
import './style.css'
import { installDemoFetch } from './demoFetch'
import App from './App.vue'
import { initLocale } from './i18n'
import { createPages, preload, warm } from './router'
import { useSession } from './session'

installDemoFetch()
initLocale()

const app = createApp(App).use(createPinia())
const session = useSession()

async function start() {
  const router = createPages()
  const initialPath = location.hash.startsWith('#/') ? location.hash.slice(1) : '/'
  preload(router, initialPath)
  await session.verify()
  app.use(router)
  await router.isReady().catch(() => {})
  app.mount('#app')
  warm()
}

void start()
