<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { api, errorMessage, type GAMInfo } from '@/lib/api'
import { useSessionStore } from '@/stores/session'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const session = useSessionStore()
const toasts = useToastsStore()

const gam = ref<GAMInfo | null>(null)
const loading = ref(true)

async function load() {
  loading.value = true
  try {
    gam.value = await api.gam()
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  if (!session.view) {
    await session.load()
  }
  await load()
})
</script>

<template>
  <section class="card">
    <header>
      <h2>{{ t('about.title') }}</h2>
    </header>
    <p class="muted">{{ t('about.description') }}</p>

    <div class="grid">
      <div class="field">
        {{ t('about.version') }}
        <span class="mono">{{ session.version || '—' }}</span>
      </div>
      <div class="field">
        {{ t('about.commit') }}
        <span class="mono">{{ session.commit || '—' }}</span>
      </div>
      <div class="field">
        {{ t('about.license') }}
        <span class="mono">MIT</span>
      </div>
      <div class="field">
        {{ t('about.gam') }}
        <span class="mono">
          {{ gam?.version || (loading ? t('common.loading') : t('dashboard.offline')) }}
        </span>
      </div>
    </div>

    <p v-if="gam?.path" class="muted small mono">{{ gam.path }}</p>
    <p v-if="gam?.error" class="notice fail">{{ gam.error }}</p>
  </section>
</template>
