<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { api, errorMessage, type GAMInfo } from '@/lib/api'
import { useSessionStore } from '@/stores/session'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const session = useSessionStore()
const toasts = useToastsStore()

const gam = ref<GAMInfo | null>(null)
const loading = ref(true)
const copied = ref(false)

// The full commit is kept in the tooltip: twelve characters are enough to
// recognise a build and they fit the row.
const shortCommit = computed(() => (session.commit ? session.commit.slice(0, 12) : ''))

async function copyCommit() {
  if (!session.commit) {
    return
  }
  try {
    await navigator.clipboard.writeText(session.commit)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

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
    <div class="section-head">
      <h2>{{ t('about.title') }}</h2>
      <div class="spacer"></div>
      <span class="badge mono">v{{ session.version || '—' }}</span>
    </div>
    <p class="muted">{{ t('about.description') }}</p>

    <dl class="kv">
      <div>
        <dt>{{ t('about.version') }}</dt>
        <dd class="mono">{{ session.version || '—' }}</dd>
      </div>
      <div>
        <dt>{{ t('about.commit') }}</dt>
        <dd>
          <span class="mono" :title="session.commit || ''">{{ shortCommit || '—' }}</span>
          <button v-if="shortCommit" class="ghost small" type="button" @click="copyCommit">
            {{ copied ? t('common.copied') : t('common.copy') }}
          </button>
        </dd>
      </div>
      <div>
        <dt>{{ t('about.license') }}</dt>
        <dd class="mono">MIT</dd>
      </div>
      <div>
        <dt>{{ t('about.gam') }}</dt>
        <dd>
          <span class="badge" :class="gam?.version ? 'ok' : 'fail'">
            {{ gam?.version || (loading ? t('common.loading') : t('dashboard.offline')) }}
          </span>
        </dd>
      </div>
    </dl>

    <p v-if="gam?.path" class="muted small mono kv-foot">{{ gam.path }}</p>
    <p v-if="gam?.error" class="notice fail">{{ gam.error }}</p>
  </section>
</template>
