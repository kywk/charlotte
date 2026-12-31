import { shallowRef } from 'vue'
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useSession } from './session'

const workbench = () => import('./WorkbenchView.vue')
const routes: RouteRecordRaw[] = [
  { path: '/', component: workbench, meta: { titleKey: 'nav.workbench' } },
  { path: '/cases', component: workbench, meta: { titleKey: 'nav.cases', cases: true } },
  { path: '/cases/new', component: () => import('./IntakeView.vue'), meta: { titleKey: 'nav.newCase', cases: true, write: true } },
  { path: '/cases/:id', component: () => import('./CaseView.vue'), meta: { titleKey: 'nav.caseDetail', cases: true } },
  { path: '/incidents', component: () => import('./IncidentsView.vue'), meta: { titleKey: 'nav.incidents', cases: true } },
  { path: '/knowledge', component: () => import('./KnowledgeView.vue'), meta: { titleKey: 'nav.knowledge', page: 'knowledge' } },
  { path: '/notifications', component: () => import('./NotificationsView.vue'), meta: { titleKey: 'nav.notifications', cases: true } },
  { path: '/search', component: () => import('./SearchView.vue'), meta: { titleKey: 'nav.search', cases: true } },
  { path: '/statistics', component: () => import('./MetricsView.vue'), meta: { titleKey: 'nav.metrics', page: 'metrics' } },
  { path: '/settings', component: () => import('./SettingsView.vue'), meta: { titleKey: 'nav.settings', page: 'settings' } },
  { path: '/deliveries', component: () => import('./DeliveriesView.vue'), meta: { titleKey: 'nav.deliveries', page: 'deliveries' } },
  { path: '/audit', component: () => import('./AuditView.vue'), meta: { titleKey: 'nav.audit', page: 'audit' } },
  { path: '/login', component: () => import('./LoginView.vue'), meta: { titleKey: 'nav.login' } },
  { path: '/members', component: () => import('./MembersView.vue'), meta: { titleKey: 'nav.members' } },
  { path: '/analysis-provider', component: () => import('./ProviderView.vue'), meta: { titleKey: 'nav.provider', provider: true } },
  { path: '/log-sources', component: () => import('./SourcesView.vue'), meta: { titleKey: 'nav.logSources', sources: true } },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

/** The page being opened is still loading. */
export const opening = shallowRef(false)
/** The address of a page whose files could not be read, for example after a release replaced them. */
export const unopened = shallowRef('')

type Loader = () => Promise<unknown>
const quietly = (load: unknown) => (load as Loader)().catch(() => {})

export function createPages() {
  const session = useSession()
  const router = createRouter({ history: createWebHistory(), routes })
  router.beforeEach(to => {
    if (!session.user && to.path !== '/login') return '/login'
    if (session.user && to.path === '/login') return '/'
    opening.value = true
  })
  router.afterEach(() => { opening.value = false; unopened.value = '' })
  router.onError((_, to) => { opening.value = false; unopened.value = to.fullPath })
  return router
}

/** Starts reading a page's files while the session is still being checked. */
export function preload(router: ReturnType<typeof createPages>, path: string) {
  for (const { components } of router.resolve(path).matched) if (components?.default) void quietly(components.default)
}

/** Reads the other permitted pages one by one while the browser is idle, so opening them needs no download. */
export function warm() {
  if ((navigator as { connection?: { saveData?: boolean } }).connection?.saveData) return
  const session = useSession()
  if (!session.user) return
  const canManageSources = session.canManage && session.user.roles.includes('admin')
  const allowed = (route: RouteRecordRaw) => {
    const meta = route.meta
    if (!route.component || route.path === '/login') return false
    if (!meta) return true
    if (meta.page) return !!session.pages[meta.page as keyof typeof session.pages]
    if (meta.sources) return !!canManageSources
    if (meta.provider || route.path === '/members') return !!session.canManage
    if (meta.write) return !!session.canWrite
    if (meta.cases) return !!session.canRead
    return true
  }
  const idle = window.requestIdleCallback ?? ((run: () => void) => window.setTimeout(run, 200))
  const left = routes.filter(allowed).map(route => route.component!)
  const next = () => {
    const load = left.shift()
    if (load) void quietly(load).then(() => idle(next))
  }
  idle(next)
}
