<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import {
  api,
  errorMessage,
  type AuditEntry,
  type SettingsPayload,
  type SettingsValues,
} from '@/lib/api'
import { LOCALE_LABELS, isLocale } from '@/i18n'
import { formatDate } from '@/lib/format'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const settings = ref<SettingsPayload | null>(null)
const entries = ref<AuditEntry[]>([])
const loading = ref(true)
const saving = ref(false)
const form = reactive<SettingsValues>({
  default_theme: 'system',
  default_locale: 'en-US',
  gam_timeout_seconds: 300,
  gam_max_concurrent_runs: 4,
  gam_max_output_bytes: 1048576,
  retention_days: 30,
  allow_raw_commands: true,
})

const localeOptions = (locales: string[] | undefined): { value: string; label: string }[] =>
  (locales ?? []).map((locale) => ({
    value: locale,
    label: isLocale(locale) ? (LOCALE_LABELS[locale] ?? locale) : locale,
  }))

function apply(payload: SettingsPayload) {
  // A save answers the same shape as a read, but the merge keeps the form
  // usable even against a server that only returns the values: replacing the
  // object outright would leave both selects without options.
  settings.value = {
    ...payload,
    locales: payload.locales ?? settings.value?.locales,
    themes: payload.themes ?? settings.value?.themes,
  }
  Object.assign(form, payload.values)
}

async function load() {
  loading.value = true
  try {
    apply(await api.settings())
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function loadAudit() {
  try {
    const page = await api.audit({ limit: 20 })
    entries.value = page.items ?? []
  } catch {
    entries.value = []
  }
}

async function save() {
  saving.value = true
  try {
    apply(await api.saveSettings({ ...form }))
    toasts.ok(t('settings.saved'))
    await loadAudit()
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    saving.value = false
  }
}

onMounted(async () => {
  await load()
  await loadAudit()
})
</script>

<template>
  <section class="card">
    <header>
      <h2>{{ t('settings.title') }}</h2>
      <div class="spacer"></div>
      <button class="primary" type="button" :disabled="saving || loading" @click="save">
        {{ saving ? t('common.loading') : t('common.save') }}
      </button>
    </header>

    <p v-if="loading" class="muted">{{ t('common.loading') }}</p>

    <form v-else class="col" @submit.prevent="save">
      <div class="grid">
        <label class="field">
          {{ t('settings.defaultTheme') }}
          <select v-model="form.default_theme">
            <option v-for="theme in settings?.themes ?? []" :key="theme" :value="theme">
              {{ theme }}
            </option>
          </select>
        </label>
        <label class="field">
          {{ t('settings.defaultLocale') }}
          <select v-model="form.default_locale">
            <option
              v-for="option in localeOptions(settings?.locales)"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="field">
          {{ t('settings.timeout') }}
          <input v-model.number="form.gam_timeout_seconds" type="number" min="10" max="86400" />
        </label>
        <label class="field">
          {{ t('settings.concurrency') }}
          <input v-model.number="form.gam_max_concurrent_runs" type="number" min="1" max="64" />
        </label>
        <label class="field">
          {{ t('settings.outputBytes') }}
          <input v-model.number="form.gam_max_output_bytes" type="number" min="1024" />
        </label>
        <label class="field">
          {{ t('settings.retention') }}
          <input v-model.number="form.retention_days" type="number" min="1" max="3650" />
        </label>
      </div>

      <label class="row">
        <input v-model="form.allow_raw_commands" type="checkbox" style="width: auto" />
        <span>
          {{ t('settings.allowRaw') }}
          <span class="muted small">— {{ t('settings.allowRawHint') }}</span>
        </span>
      </label>
    </form>
  </section>

  <section v-if="settings" class="card">
    <header>
      <h2>{{ t('settings.defaults') }}</h2>
    </header>
    <div class="table-wrap">
      <table>
        <tbody>
          <tr>
            <th>{{ t('settings.defaultTheme') }}</th>
            <td class="mono">{{ settings.defaults.default_theme }}</td>
          </tr>
          <tr>
            <th>{{ t('settings.defaultLocale') }}</th>
            <td class="mono">{{ settings.defaults.default_locale }}</td>
          </tr>
          <tr>
            <th>{{ t('settings.timeout') }}</th>
            <td class="mono">{{ settings.defaults.gam_timeout_seconds }}</td>
          </tr>
          <tr>
            <th>{{ t('settings.concurrency') }}</th>
            <td class="mono">{{ settings.defaults.gam_max_concurrent_runs }}</td>
          </tr>
          <tr>
            <th>{{ t('settings.outputBytes') }}</th>
            <td class="mono">{{ settings.defaults.gam_max_output_bytes }}</td>
          </tr>
          <tr>
            <th>{{ t('settings.retention') }}</th>
            <td class="mono">{{ settings.defaults.retention_days }}</td>
          </tr>
          <tr>
            <th>{{ t('settings.allowRaw') }}</th>
            <td class="mono">{{ settings.defaults.allow_raw_commands ? 'true' : 'false' }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>

  <section class="card">
    <header>
      <h2>{{ t('settings.audit') }}</h2>
      <div class="spacer"></div>
      <button type="button" @click="loadAudit">{{ t('common.refresh') }}</button>
    </header>

    <p v-if="!entries.length" class="empty">{{ t('settings.empty') }}</p>
    <div v-else class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>{{ t('common.created') }}</th>
            <th>{{ t('common.operator') }}</th>
            <th>{{ t('common.actions') }}</th>
            <th>{{ t('common.project') }}</th>
            <th>{{ t('common.status') }}</th>
            <th>IP</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="entry in entries" :key="entry.id">
            <td class="small muted">{{ formatDate(entry.at, prefs.locale) }}</td>
            <td class="small">{{ entry.operator || '—' }}</td>
            <td class="mono small">{{ entry.action }}</td>
            <td class="small">{{ entry.project || '—' }}</td>
            <td class="small">{{ entry.target || entry.detail || '—' }}</td>
            <td class="mono small">{{ entry.client_ip || '—' }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
