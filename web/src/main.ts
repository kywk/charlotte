import { createApp } from 'vue'
import { createPinia } from 'pinia'
import 'element-plus/theme-chalk/base.css'
import 'element-plus/theme-chalk/el-button.css'
import './style.css'
import './dogstack.css'
import App from './App.vue'
import { connect, t } from './i18n'
import * as packs from 'virtual:locales'
import { createPages, preload, warm } from './router'
import { useSession } from './session'
import { api } from './api'

const app = createApp(App).use(createPinia())
const session = useSession()

async function start() {
  const ready = connect(packs)
  let router: ReturnType<typeof createPages>
  if (location.pathname === '/auth/callback') {
    const params = new URLSearchParams(location.search)
    const code = params.get('code')
    const state = params.get('state')
    try {
      if (!code || !state) throw new Error()
      session.set(await api.callback(code, state))
    } catch {
      session.set(undefined, () => t('alert.oidcIncomplete'))
    } finally {
      history.replaceState(null, '', '/')
    }
    // Only now, because the router keeps the address it starts with and that held a one-time code.
    router = createPages()
  } else {
    router = createPages()
    preload(router, location.pathname)
    await session.verify()
  }

  app.use(router)
  // A page that cannot be read still leaves a workbench that explains it.
  await router.isReady().catch(() => {})
  await ready
  app.mount('#app')
  warm()
}
void start()
