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
import SearchView from './SearchView.vue'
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
      { path: '/', component: WorkbenchView, meta: { title: '工作台' } },
      { path: '/cases', component: WorkbenchView, meta: { title: '案件中心', cases: true } },
      { path: '/cases/new', component: IntakeView, meta: { title: '新增報案', cases: true, write: true } },
      { path: '/cases/:id', component: CaseView, meta: { title: '案件詳情', cases: true } },
      { path: '/incidents', component: IncidentsView, meta: { title: '系統異常', cases: true } },
      { path: '/knowledge', component: KnowledgeView, meta: { title: '知識庫', page: 'knowledge' } },
      { path: '/notifications', component: NotificationsView, meta: { title: '通知', cases: true } },
      { path: '/search', component: SearchView, meta: { title: '搜尋', cases: true } },
      { path: '/statistics', component: MetricsView, meta: { title: '統計', page: 'metrics' } },
      { path: '/settings', component: SettingsView, meta: { title: '站點設定', page: 'settings' } },
      { path: '/deliveries', component: DeliveriesView, meta: { title: '投遞紀錄', page: 'deliveries' } },
      { path: '/audit', component: AuditView, meta: { title: '稽核紀錄', page: 'audit' } },
      { path: '/login', component: LoginView, meta: { title: '登入' } },
      { path: '/members', component: MembersView, meta: { title: '成員管理' } },
      { path: '/analysis-provider', component: ProviderView, meta: { title: '分析管道', provider: true } },
      { path: '/log-sources', component: SourcesView, meta: { title: '日誌來源管理', sources: true } },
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
