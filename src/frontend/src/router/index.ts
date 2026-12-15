import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { usePreferencesStore } from '../stores/preferences'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    component: () => import('../views/HomeView.vue'),
  },
  {
    path: '/library',
    component: () => import('../views/LibraryView.vue'),
  },
  {
    path: '/reader',
    component: () => import('../views/ReaderView.vue'),
  },
  {
    name: 'lan-resume',
    path: '/lan/read/:fingerprint([a-f0-9]{64})',
    component: () => import('../views/LANResumeView.vue'),
  },
  {
    path: '/logs',
    component: () => import('../views/LogsView.vue'),
    meta: { requiresAdmin: true },
  },
  {
    path: '/login',
    component: () => import('../views/LoginView.vue'),
    meta: { fullscreen: true, public: true },
  },
  {
    path: '/register',
    component: () => import('../views/RegisterView.vue'),
    meta: { fullscreen: true, public: true },
  },
  {
    path: '/settings',
    component: () => import('../views/SettingsView.vue'),
  },
  {
    path: '/network',
    redirect: '/settings',
    meta: { requiresAdmin: true },
  },
  {
    path: '/admin/approvals',
    component: () => import('../views/AdminView.vue'),
    meta: { requiresAdmin: true },
  },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
})

router.beforeEach(async (to, from) => {
  const authStore = useAuthStore()

  if (authStore.isInitializing) {
    await authStore.checkAuth()
  }

  if (!to.meta.public && !authStore.isAuthenticated) {
    if (to.name === 'lan-resume') {
      return { path: '/login', query: { chapter: String(to.params.fingerprint) } }
    }
    return '/login'
  }

  if (to.name === 'lan-resume' && !authStore.user?.lan) return '/'

  if (to.meta.requiresAdmin && authStore.user?.role !== 'admin') {
    return '/'
  }

  // Resolve the mode alongside the reader chunk. Query-only turns reuse the same reader.
  if (to.path === '/reader' && from.path !== '/reader') {
    const preferences = usePreferencesStore()
    if (!preferences.hasLoaded) void preferences.loadPreferences()
  }

  if ((to.path === '/login' || to.path === '/register') && authStore.isAuthenticated) {
    if (authStore.user?.lan && to.query.local === '1') return '/library'
    return '/'
  }
})

export default router
