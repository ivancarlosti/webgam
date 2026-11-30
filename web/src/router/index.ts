// Router.
//
// Everything except the login screen lives under the authenticated shell. Views
// are imported lazily so a first paint of the dashboard never downloads the rest.
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router';

import { useAuthStore } from '@/stores/auth';

export type RouteName =
  | 'login'
  | 'dashboard'
  | 'projects'
  | 'project'
  | 'console'
  | 'runs'
  | 'run'
  | 'jobs'
  | 'job-edit'
  | 'gam'
  | 'settings'
  | 'tokens'
  | 'audit'
  | 'about'
  | 'not-found';

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { public: true },
  },
  {
    path: '/',
    component: () => import('@/components/AppShell.vue'),
    children: [
      { path: '', name: 'dashboard', component: () => import('@/views/DashboardView.vue') },
      { path: 'projects', name: 'projects', component: () => import('@/views/ProjectsView.vue') },
      {
        path: 'projects/:slug',
        name: 'project',
        component: () => import('@/views/ProjectView.vue'),
        props: true,
      },
      { path: 'console', name: 'console', component: () => import('@/views/ConsoleView.vue') },
      { path: 'runs', name: 'runs', component: () => import('@/views/RunsView.vue') },
      { path: 'runs/:id', name: 'run', component: () => import('@/views/RunView.vue'), props: true },
      { path: 'jobs', name: 'jobs', component: () => import('@/views/JobsView.vue') },
      {
        path: 'jobs/:id/edit',
        name: 'job-edit',
        component: () => import('@/views/JobEditView.vue'),
        props: true,
      },
      { path: 'gam', name: 'gam', component: () => import('@/views/GamView.vue') },
      { path: 'settings', name: 'settings', component: () => import('@/views/SettingsView.vue') },
      { path: 'tokens', name: 'tokens', component: () => import('@/views/TokensView.vue') },
      { path: 'audit', name: 'audit', component: () => import('@/views/AuditView.vue') },
      { path: 'about', name: 'about', component: () => import('@/views/AboutView.vue') },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('@/views/NotFoundView.vue'),
    meta: { public: true },
  },
];

export const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior(to, _from, saved) {
    if (saved) {
      return saved;
    }
    if (to.hash) {
      return { el: to.hash, behavior: 'smooth' };
    }
    return { top: 0 };
  },
});

/**
 * The guard loads the session once per page and sends an anonymous visitor to
 * the login screen, remembering where they were headed.
 */
router.beforeEach(async (to) => {
  const auth = useAuthStore();
  if (!auth.loaded) {
    await auth.load();
  }
  if (to.meta.public) {
    if (to.name === 'login' && auth.authenticated) {
      return { name: 'dashboard' };
    }
    return true;
  }
  if (!auth.authenticated) {
    return { name: 'login', query: { redirect_to: to.fullPath } };
  }
  return true;
});

export default router;
