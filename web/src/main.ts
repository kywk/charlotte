import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import 'element-plus/theme-chalk/base.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import 'element-plus/theme-chalk/el-button.css'
import 'element-plus/theme-chalk/el-input.css'
import './style.css'
import App from './App.vue'
import LoginView from './LoginView.vue'
import WorkbenchView from './WorkbenchView.vue'
import IntakeView from './IntakeView.vue'
import CaseView from './CaseView.vue'
import IncidentsView from './IncidentsView.vue'
import KnowledgeView from './KnowledgeView.vue'
import NotificationsView from './NotificationsView.vue'
import MetricsView from './MetricsView.vue'
import SettingsView from './SettingsView.vue'
import DeliveriesView from './DeliveriesView.vue'
import AuditView from './AuditView.vue'
import MembersView from './MembersView.vue'
import ProviderView from './ProviderView.vue'
import SourcesView from './SourcesView.vue'
import { useSession } from './session'
import { api } from './api'

const app = createApp(App).use(createPinia())
const session = useSession()

async function start() {
  if (location.pathname === '/auth/callback') {
    const params = new URLSearchParams(location.search)
    const code = params.get('code')
    const state = params.get('state')
    try {
      if (!code || !state) throw new Error()
      session.set(await api.callback(code, state))
    } catch {
      session.set(undefined, '企業登入未完成，請重新登入。')
    } finally {
      history.replaceState(null, '', '/')
    }
  } else {
    await session.verify()
  }

  const router = createRouter({
    history: createWebHistory(),
    routes: [
      { path: '/', component: WorkbenchView },
      { path: '/cases', component: WorkbenchView, meta: { cases: true } },
      { path: '/cases/new', component: IntakeView, meta: { cases: true, write: true } },
      { path: '/cases/:id', component: CaseView, meta: { cases: true } },
      { path: '/incidents', component: IncidentsView, meta: { cases: true } },
      { path: '/knowledge', component: KnowledgeView, meta: { page: 'knowledge' } },
      { path: '/notifications', component: NotificationsView, meta: { cases: true } },
      { path: '/metrics', component: MetricsView, meta: { page: 'metrics' } },
      { path: '/settings', component: SettingsView, meta: { page: 'settings' } },
      { path: '/deliveries', component: DeliveriesView, meta: { page: 'deliveries' } },
      { path: '/audit', component: AuditView, meta: { page: 'audit' } },
      { path: '/login', component: LoginView },
      { path: '/members', component: MembersView },
      { path: '/analysis-provider', component: ProviderView, meta: { provider: true } },
      { path: '/log-sources', component: SourcesView, meta: { sources: true } },
      { path: '/:pathMatch(.*)*', redirect: '/' },
    ],
  })
  router.beforeEach(to => {
    if (!session.user && to.path !== '/login') return '/login'
    if (session.user && to.path === '/login') return '/'
  })
  app.use(router)
  await router.isReady()
  app.mount('#app')
}
void start()
