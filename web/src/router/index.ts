// The SPA uses history mode: the Go server answers every unknown GET with
// index.html, so a deep link works after a refresh.
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import { useSessionStore } from '@/stores/session'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { blank: true, open: true },
  },
  { path: '/', name: 'dashboard', component: () => import('@/views/DashboardView.vue') },
  { path: '/projects', name: 'projects', component: () => import('@/views/ProjectsView.vue') },
  {
    path: '/actions/:slug?',
    name: 'actions',
    component: () => import('@/views/ActionsView.vue'),
    props: true,
  },
  {
    path: '/projects/:slug',
    name: 'project',
    component: () => import('@/views/ProjectDetailView.vue'),
    props: true,
  },
  { path: '/console', name: 'console', component: () => import('@/views/ConsoleView.vue') },
  { path: '/runs', name: 'runs', component: () => import('@/views/RunsView.vue') },
  {
    path: '/runs/:id',
    name: 'run',
    component: () => import('@/views/RunDetailView.vue'),
    props: true,
  },
  { path: '/token', name: 'token', component: () => import('@/views/TokenView.vue') },
  { path: '/settings', name: 'settings', component: () => import('@/views/SettingsView.vue') },
  { path: '/about', name: 'about', component: () => import('@/views/AboutView.vue') },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

export const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 }),
})

// The guard loads the session once per page life: it decides whether the login
// screen is shown and seeds the browser defaults on the very first visit.
router.beforeEach(async (to) => {
  const session = useSessionStore()
  if (!session.view) {
    await session.load()
  }
  if (to.meta.open === true) {
    if (session.authenticated && session.mode !== 'none') {
      return { name: 'dashboard' }
    }
    return true
  }
  if (!session.authenticated) {
    return { name: 'login', query: { next: to.fullPath } }
  }
  return true
})
