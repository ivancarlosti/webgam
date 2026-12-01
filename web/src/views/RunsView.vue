<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'

import StatusBadge from '@/components/StatusBadge.vue'
import { api, errorMessage, type Project, type Run } from '@/lib/api'
import { formatDate, formatDuration, shortCommand } from '@/lib/format'
import { RUN_STATUSES, useStatusLabel } from '@/lib/labels'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()
const statusLabel = useStatusLabel()
const statuses = RUN_STATUSES.map((status) => ({ value: status, label: statusLabel(status) }))

const limit = 25
const projects = ref<Project[]>([])
const runs = ref<Run[]>([])
const total = ref(0)
const offset = ref(0)
const loading = ref(true)
const filter = ref({ project: '', status: '' })

async function load() {
  loading.value = true
  try {
    const page = await api.runs({
      project: filter.value.project || undefined,
      status: filter.value.status || undefined,
      limit,
      offset: offset.value,
    })
    runs.value = page.items ?? []
    total.value = page.total ?? 0
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

// go moves the page cursor and reloads, keeping the current filters.
function go(direction: 1 | -1) {
  const next = offset.value + direction * limit
  offset.value = Math.max(0, next)
  void load()
}

async function loadProjects() {
  try {
    const page = await api.projects()
    projects.value = page.items ?? []
  } catch {
    projects.value = []
  }
}

watch(
  () => [filter.value.project, filter.value.status],
  () => {
    offset.value = 0
    void load()
  },
)

onMounted(() => {
  void loadProjects()
  void load()
})
</script>

<template>
  <section class="card">
    <header>
      <h2>{{ t('runs.title') }}</h2>
      <div class="spacer"></div>
      <button type="button" :disabled="loading" @click="load">{{ t('common.refresh') }}</button>
    </header>

    <div class="grid">
      <label class="field">
        {{ t('common.project') }}
        <select v-model="filter.project">
          <option value="">{{ t('runs.all') }}</option>
          <option v-for="project in projects" :key="project.slug" :value="project.slug">
            {{ project.slug }}
          </option>
        </select>
      </label>
      <label class="field">
        {{ t('common.status') }}
        <select v-model="filter.status">
          <option value="">{{ t('runs.all') }}</option>
          <option v-for="status in statuses" :key="status.value" :value="status.value">
            {{ status.label }}
          </option>
        </select>
      </label>
    </div>

    <p v-if="loading" class="muted">{{ t('common.loading') }}</p>
    <p v-else-if="!runs.length" class="empty">{{ t('runs.empty') }}</p>
    <div v-else class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>#</th>
            <th>{{ t('common.created') }}</th>
            <th>{{ t('common.project') }}</th>
            <th>{{ t('common.command') }}</th>
            <th>{{ t('common.status') }}</th>
            <th>{{ t('common.duration') }}</th>
            <th>{{ t('common.source') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="run in runs" :key="run.id">
            <td class="mono">
              <RouterLink :to="`/runs/${run.id}`">{{ run.id }}</RouterLink>
            </td>
            <td class="small muted">{{ formatDate(run.created_at, prefs.locale) }}</td>
            <td>{{ run.project_slug }}</td>
            <td class="mono">{{ shortCommand(run.command) }}</td>
            <td><StatusBadge :status="run.status" /></td>
            <td class="small muted">{{ formatDuration(run.duration_ms, prefs.locale) }}</td>
            <td class="small muted">{{ run.source }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="row" style="margin-top: 12px">
      <button
        type="button"
        :disabled="offset === 0 || loading"
        @click="go(-1)"
      >
        {{ t('common.prev') }}
      </button>
      <span class="muted small">
        {{ total ? offset + 1 : 0 }}–{{ Math.min(offset + limit, total) }} / {{ total }}
      </span>
      <button type="button" :disabled="offset + limit >= total || loading" @click="go(1)">
        {{ t('common.next') }}
      </button>
    </div>
  </section>
</template>
