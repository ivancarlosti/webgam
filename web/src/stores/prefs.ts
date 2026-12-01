import { defineStore } from 'pinia'

export type Theme = 'system' | 'light' | 'dark'

const THEME_KEY = 'webgam.theme'
const LOCALE_KEY = 'webgam.locale'

// resolveTheme follows the operating system when the choice is "system".
function resolveTheme(theme: Theme): 'light' | 'dark' {
  if (theme === 'light' || theme === 'dark') {
    return theme
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

// usePrefsStore keeps the colour scheme and the language in localStorage and
// mirrors them onto <html> so CSS and the browser both agree.
export const usePrefsStore = defineStore('prefs', {
  state: () => ({
    theme: 'system' as Theme,
    locale: 'en-US',
    ready: false,
  }),

  getters: {
    direction: (state) => (state.locale === 'ar-SA' ? 'rtl' : 'ltr'),
    resolvedTheme: (state) => resolveTheme(state.theme),
  },

  actions: {
    // init merges the server defaults with whatever this browser chose before.
    init(defaults: { theme: string; locale: string }) {
      const storedTheme = localStorage.getItem(THEME_KEY)
      const storedLocale = localStorage.getItem(LOCALE_KEY)
      this.theme = (storedTheme ?? defaults.theme ?? 'system') as Theme
      this.locale = storedLocale ?? defaults.locale ?? 'en-US'
      this.ready = true
      this.apply()
      window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
        if (this.theme === 'system') {
          this.apply()
        }
      })
    },

    setTheme(theme: Theme) {
      this.theme = theme
      localStorage.setItem(THEME_KEY, theme)
      this.apply()
    },

    setLocale(locale: string) {
      this.locale = locale
      localStorage.setItem(LOCALE_KEY, locale)
      this.apply()
    },

    apply() {
      const root = document.documentElement
      root.dataset.theme = resolveTheme(this.theme)
      root.lang = this.locale
      root.dir = this.direction
    },
  },
})
