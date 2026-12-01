// The i18n bundle. The backend owns the list of supported locales
// (models.Locales) and the SPA mirrors it here, one JSON file per locale.
import { createI18n } from 'vue-i18n'

import arSA from '@/i18n/locales/ar-SA.json'
import enUS from '@/i18n/locales/en-US.json'
import esES from '@/i18n/locales/es-ES.json'
import frFR from '@/i18n/locales/fr-FR.json'
import hiIN from '@/i18n/locales/hi-IN.json'
import ptBR from '@/i18n/locales/pt-BR.json'
import zhCN from '@/i18n/locales/zh-CN.json'

export const DEFAULT_LOCALE = 'en-US'

// locale labels are written in the language itself so the picker is readable
// whatever the current interface language is.
export const LOCALE_LABELS: Record<string, string> = {
  'en-US': 'English',
  'pt-BR': 'Português (Brasil)',
  'es-ES': 'Español',
  'fr-FR': 'Français',
  'zh-CN': '简体中文',
  'hi-IN': 'हिन्दी',
  'ar-SA': 'العربية',
}

const messages = {
  'en-US': enUS,
  'pt-BR': ptBR,
  'es-ES': esES,
  'fr-FR': frFR,
  'zh-CN': zhCN,
  'hi-IN': hiIN,
  'ar-SA': arSA,
}

// Locale is closed over the catalogues that are actually bundled.
export type Locale = keyof typeof messages

export const i18n = createI18n({
  legacy: false,
  locale: DEFAULT_LOCALE,
  fallbackLocale: DEFAULT_LOCALE,
  messages,
  missingWarn: false,
  fallbackWarn: false,
})

// isLocale guards anything that arrives from localStorage or the API.
export function isLocale(value: string | null | undefined): value is Locale {
  return typeof value === 'string' && Object.prototype.hasOwnProperty.call(messages, value)
}

// applyLocale pushes a locale into vue-i18n; unknown values fall back to English.
export function applyLocale(value: string) {
  i18n.global.locale.value = isLocale(value) ? value : DEFAULT_LOCALE
}

// localeOptions lists the locales the picker offers.
export function localeOptions(): { code: string; label: string }[] {
  return Object.keys(messages).map((code) => ({ code, label: LOCALE_LABELS[code] ?? code }))
}
