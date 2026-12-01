<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'

import StatusBadge from '@/components/StatusBadge.vue'
import { api, errorMessage, type Dashboard, type GAMInfo, type Run } from '@/lib/api'
import { formatDate, formatDuration, shortCommand } from '@/lib/format'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const stats = ref<Dashboard | null>(null)
const gam = ref<GAMInfo | null>(null)
const recent = ref<Run[]>([])
const loading = ref(true)
const probing = ref(false)

async function load() {
  loading.value = true
  try {
    const [summary, info, runs] = await Promise.all([api.stats(), api.gam(), api.runs({ limit: 8 })])
    stats.value = summary
    gam.value = info
    recent.value = runs.items ?? []
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function probe() {
  probing.value = true
  try {
    gam.value = await api.gamRefresh()
    toasts.ok(t('dashboard.checked'))
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    probing.value = false
  }
}

onMounted(load)
</script>

<template>
  <p v-if="loading" class="muted">{{ t('common.loading') }}</p>

  <template v-else>
    <section class="grid">
      <div class="card stat">
        <span class="label">{{ t('dashboard.projects') }}</span>
        <span class="value">{{ stats?.projects ?? 0 }}</span>
        <span class="hint">{{ t('dashboard.enabled') }}: {{ stats?.enabled_projects ?? 0 }}</span>
      </div>
      <div class="card stat">
        <span class="label">{{ t('dashboard.running') }}</span>
        <span class="value">{{ stats?.running ?? 0 }}</span>
      </div>
      <div class="card stat">
        <span class="label">{{ t('dashboard.runs24h') }}</span>
        <span class="value">{{ stats?.runs_24h ?? 0 }}</span>
      </div>
      <div class="card stat">
        <span class="label">{{ t('dashboard.failed24h') }}</span>
        <span class="value">{{ stats?.failed_24h ?? 0 }}</span>
      </div>
    </section>

    <section class="grid">
      <div class="card">
        <header>
          <h2>{{ t('dashboard.gam') }}</h2>
          <div class="spacer"></div>
          <span class="badge" :class="gam?.available ? 'ok' : 'fail'">
            {{ gam?.available ? t('dashboard.online') : t('dashboard.offline') }}
          </span>
        </header>
        <p class="mono small">{{ gam?.path || '—' }}</p>
        <p class="muted small">{{ gam?.version || gam?.error || '—' }}</p>
        <div class="row">
          <button type="button" :disabled="probing" @click="probe">
            {{ probing ? t('common.loading') : t('dashboard.refresh_gam') }}
          </button>
          <span class="muted small">{{ formatDate(gam?.checked_at, prefs.locale) }}</span>
        </div>
      </div>

      <div class="card">
        <header>
          <h2>{{ t('dashboard.database') }}</h2>
          <div class="spacer"></div>
          <span class="badge" :class="stats?.database_ok ? 'ok' : 'fail'">
            {{ stats?.database_ok ? t('dashboard.online') : t('dashboard.offline') }}
          </span>
        </header>
        <p class="small">
          {{ t('dashboard.token') }}:
          <span class="badge" :class="stats?.token_active ? 'ok' : ''">
            {{
              stats?.token_active
                ? `${stats?.active_tokens} · ${t('dashboard.active')}`
                : t('dashboard.missing')
            }}
          </span>
        </p>
        <p class="small">{{ t('dashboard.auth') }}: <span class="mono">{{ stats?.auth_mode }}</span></p>
      </div>
    </section>

    <section class="card">
      <header>
        <h2>{{ t('dashboard.recent') }}</h2>
        <div class="spacer"></div>
        <RouterLink class="btn small" to="/runs">{{ t('nav.runs') }}</RouterLink>
      </header>
      <div v-if="recent.length" class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{{ t('common.created') }}</th>
              <th>{{ t('common.project') }}</th>
              <th>{{ t('common.command') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('common.duration') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="run in recent" :key="run.id">
              <td class="small muted">{{ formatDate(run.created_at, prefs.locale) }}</td>
              <td>{{ run.project_slug }}</td>
              <td class="mono">
                <RouterLink :to="`/runs/${run.id}`">{{ shortCommand(run.command) }}</RouterLink>
              </td>
              <td><StatusBadge :status="run.status" /></td>
              <td class="small muted">{{ formatDuration(run.duration_ms, prefs.locale) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="empty">{{ t('runs.empty') }}</p>
    </section>
  </template>
</template>
