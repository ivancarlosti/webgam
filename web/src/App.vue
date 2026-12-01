<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'

import ToastStack from '@/components/ToastStack.vue'
import { applyLocale, localeOptions } from '@/i18n'
import { usePrefsStore, type Theme } from '@/stores/prefs'
import { useSessionStore } from '@/stores/session'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const prefs = usePrefsStore()
const session = useSessionStore()

const locales = localeOptions()
const themes: Theme[] = ['system', 'light', 'dark']

// The navigation labels are translated eagerly so the template never has to
// call t() with a dynamic key.
const links = computed(() => [
  { to: '/', label: t('nav.dashboard') },
  { to: '/projects', label: t('nav.projects') },
  { to: '/actions', label: t('nav.actions') },
  { to: '/console', label: t('nav.console') },
  { to: '/runs', label: t('nav.runs') },
  { to: '/token', label: t('nav.token') },
  { to: '/settings', label: t('nav.settings') },
  { to: '/about', label: t('nav.about') },
])

const titles = computed<Record<string, string>>(() => ({
  dashboard: t('nav.dashboard'),
  projects: t('nav.projects'),
  project: t('projects.details'),
  actions: t('nav.actions'),
  console: t('nav.console'),
  runs: t('nav.runs'),
  run: t('runs.details'),
  token: t('nav.token'),
  settings: t('nav.settings'),
  about: t('nav.about'),
}))

function themeLabel(theme: Theme): string {
  switch (theme) {
    case 'light':
      return t('theme.light')
    case 'dark':
      return t('theme.dark')
    default:
      return t('theme.system')
  }
}

const title = computed(() => titles.value[String(route.name ?? '')] ?? t('app.name'))
const bare = computed(() => route.meta.blank === true)
const canLogout = computed(() => session.mode === 'account' || session.mode === 'keycloak')

watch(
  () => prefs.locale,
  (locale) => applyLocale(locale),
  { immediate: true },
)

async function logout() {
  if (session.mode === 'keycloak') {
    // A full-page navigation is what lets the provider clear its own SSO
    // cookies; the endpoint clears this session and redirects to it.
    window.location.assign('/api/auth/keycloak/logout')
    return
  }
  await session.logout().catch(() => undefined)
  await router.push({ name: 'login' })
}
</script>

<template>
  <div v-if="bare" class="login-page">
    <RouterView />
    <ToastStack />
  </div>

  <div v-else class="shell">
    <aside class="sidebar">
      <div class="brand">
        <div>
          <strong>{{ t('app.name') }}</strong>
          <small>{{ t('app.tagline') }}</small>
        </div>
      </div>

      <RouterLink v-for="link in links" :key="link.to" class="nav-link" :to="link.to">
        {{ link.label }}
      </RouterLink>

      <div class="sidebar-footer">
        <div v-if="session.displayName" class="identity">{{ session.displayName }}</div>
        <label class="field small">
          {{ t('theme.label') }}
          <select :value="prefs.theme" @change="prefs.setTheme(($event.target as HTMLSelectElement).value as Theme)">
            <option v-for="theme in themes" :key="theme" :value="theme">{{ themeLabel(theme) }}</option>
          </select>
        </label>
        <label class="field small">
          {{ t('locale.label') }}
          <select :value="prefs.locale" @change="prefs.setLocale(($event.target as HTMLSelectElement).value)">
            <option v-for="locale in locales" :key="locale.code" :value="locale.code">{{ locale.label }}</option>
          </select>
        </label>
        <button v-if="canLogout" class="ghost small" type="button" @click="logout">
          {{ t('nav.logout') }}
        </button>
      </div>
    </aside>

    <div class="main">
      <header class="topbar">
        <h1>{{ title }}</h1>
        <div class="spacer"></div>
        <span v-if="session.version" class="badge mono">v{{ session.version }}</span>
      </header>
      <main class="content">
        <RouterView />
      </main>
    </div>

    <ToastStack />
  </div>
</template>
