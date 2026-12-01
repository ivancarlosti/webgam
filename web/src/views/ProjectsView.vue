<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'

import { api, errorMessage, type Project } from '@/lib/api'
import { formatDate } from '@/lib/format'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const projects = ref<Project[]>([])
const loading = ref(true)
const creating = ref(false)
const form = ref({ slug: '', admin_email: '', customer_id: '' })

async function load() {
  loading.value = true
  try {
    const page = await api.projects()
    projects.value = page.items ?? []
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function create() {
  creating.value = true
  try {
    const project = await api.createProject({
      slug: form.value.slug,
      admin_email: form.value.admin_email || undefined,
      customer_id: form.value.customer_id || undefined,
    })
    toasts.ok(t('projects.created'))
    form.value = { slug: '', admin_email: '', customer_id: '' }
    await load()
    return project
  } catch (error) {
    toasts.error(errorMessage(error))
    return null
  } finally {
    creating.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="card">
    <header>
      <h2>{{ t('projects.title') }}</h2>
      <div class="spacer"></div>
      <button type="button" :disabled="loading" @click="load">{{ t('common.refresh') }}</button>
    </header>

    <p v-if="loading" class="muted">{{ t('common.loading') }}</p>
    <p v-else-if="!projects.length" class="empty">{{ t('projects.empty') }}</p>
    <div v-else class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>{{ t('projects.slug') }}</th>
            <th>{{ t('projects.admin') }}</th>
            <th>{{ t('projects.auth') }}</th>
            <th>{{ t('common.status') }}</th>
            <th>{{ t('projects.lastSeen') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="project in projects" :key="project.slug">
            <td>
              <RouterLink :to="`/projects/${project.slug}`" class="mono">{{ project.slug }}</RouterLink>
              <div v-if="project.name && project.name !== project.slug" class="small muted">
                {{ project.name }}
              </div>
            </td>
            <td class="small">{{ project.admin_email || '—' }}</td>
            <td class="small mono">{{ project.auth_mode }}</td>
            <td>
              <span class="badge" :class="project.enabled ? 'ok' : ''">
                {{ project.enabled ? t('projects.enabled') : t('projects.disabled') }}
              </span>
              <span v-if="project.missing" class="badge fail">{{ t('projects.missing') }}</span>
              <span v-if="project.unmanaged" class="badge busy">{{ t('projects.unmanaged') }}</span>
              <span v-if="project.warnings?.length" class="badge busy">
                {{ t('projects.warnings') }}: {{ project.warnings.length }}
              </span>
            </td>
            <td class="small muted">{{ formatDate(project.last_seen_at, prefs.locale) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>

  <section class="card">
    <header>
      <h2>{{ t('projects.create_title') }}</h2>
    </header>
    <form class="grid" @submit.prevent="create">
      <label class="field">
        {{ t('projects.slug') }}
        <input v-model="form.slug" name="slug" required pattern="[A-Za-z0-9._-]+" />
      </label>
      <label class="field">
        {{ t('projects.admin') }}
        <input v-model="form.admin_email" name="admin_email" type="email" autocomplete="off" />
      </label>
      <label class="field">
        {{ t('projects.customer') }}
        <input v-model="form.customer_id" name="customer_id" autocomplete="off" />
      </label>
      <div class="row" style="align-items: end">
        <button class="primary" type="submit" :disabled="creating">
          {{ creating ? t('common.loading') : t('projects.create') }}
        </button>
      </div>
    </form>
  </section>
</template>
