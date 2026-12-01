import { defineStore } from 'pinia'

import { api, ApiError, type SessionView } from '@/lib/api'
import { usePrefsStore } from '@/stores/prefs'

// useSessionStore holds the answer to "who am I" and the login flow.
export const useSessionStore = defineStore('session', {
  state: () => ({
    loading: true,
    view: null as SessionView | null,
    error: '',
  }),

  getters: {
    authenticated: (state) => state.view?.authenticated ?? false,
    mode: (state) => state.view?.mode ?? 'none',
    keycloakEnabled: (state) => state.view?.keycloak ?? false,
    recaptchaSiteKey: (state) => state.view?.recaptcha?.site_key ?? '',
    displayName(state): string {
      const user = state.view?.user
      if (!user) {
        return ''
      }
      return user.name || user.email || user.username || user.sub || ''
    },
    version: (state) => state.view?.app.version ?? '',
    commit: (state) => state.view?.app.commit ?? '',
  },

  actions: {
    // load fetches the session and applies the server-side defaults the first
    // time this browser sees the instance.
    async load() {
      this.loading = true
      try {
        const view = await api.session()
        this.view = view
        const prefs = usePrefsStore()
        if (!prefs.ready) {
          prefs.init(view.defaults)
        }
        this.error = ''
      } catch (error) {
        this.error = error instanceof ApiError ? error.message : String(error)
      } finally {
        this.loading = false
      }
    },

    async login(login: string, password: string, captcha: string) {
      const view = await api.login(login, password, captcha)
      this.view = view
      return view
    },

    async logout() {
      await api.logout()
      if (this.view) {
        this.view = { ...this.view, authenticated: false, user: null }
      }
    },
  },
})
