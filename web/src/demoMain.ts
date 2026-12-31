import { createApp, h } from 'vue'
import { createPinia } from 'pinia'
import 'element-plus/theme-chalk/base.css'
import 'element-plus/theme-chalk/el-button.css'
import './style.css'
import './dogstack.css'
import { installDemoFetch } from './demoFetch'
import App from './App.vue'
import { RouterView } from 'vue-router'
import { usePreferences } from './preferences'
import { connect, setLocale } from './i18n'
import * as packs from 'virtual:locales'
import { createPages, preload, warm } from './router'
import { useSession } from './session'

const preview = window !== window.top && new URLSearchParams(location.search).get('preview') === '1'
installDemoFetch(preview)

// Render the same routed components without a second header and sidebar.
const Preview = { render: () => h('main', { id: 'main' }, [h(RouterView)]) }
const app = createApp(preview ? Preview : App).use(createPinia())
const session = useSession()

async function start() {
  await connect(packs)
  const router = createPages()
  const initialPath = location.hash.startsWith('#/') ? location.hash.slice(1) : '/'
  if (preview) {
    const prefs = usePreferences()
    let role = 'engineer'
    router.afterEach((to, from, failure) => {
      if (failure || !from.matched.length) return
      window.scrollTo(0, 0)
      window.dispatchEvent(new CustomEvent('preview-route', { detail: to.path }))
    })
    window.addEventListener('preview', async event => {
      const options = (event as CustomEvent<{ locale: string; role: string; path?: string }>).detail
      void setLocale(options.locale)
      if (options.role !== role) {
        role = options.role
        await fetch('/api/v1/auth/login', { method: 'POST', body: JSON.stringify({ username: role }) })
        await session.verify()
      }
      if (options.path) {
        await router.isReady()
        await router.replace(options.path)
      }
    })
    await session.verify()
    await prefs.load()
  }
  preload(router, initialPath)
  if (!preview) await session.verify()
  app.use(router)
  await router.isReady().catch(() => {})
  app.mount('#app')
  if (!preview) warm()
}

void start()
