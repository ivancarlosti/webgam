<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { api, errorMessage, type TokenState, type TokenView } from '@/lib/api'
import { formatDate } from '@/lib/format'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const state = ref<TokenState | null>(null)
const token = ref<TokenView | null>(null)
const loading = ref(true)
const busy = ref(false)
const name = ref('')
const cidrs = ref('')
const secret = ref('')
const copied = ref(false)

const active = computed(() => !!state.value?.has_token && !!token.value?.active)

function apply(next: TokenState) {
  state.value = next
  token.value = next.token
  cidrs.value = (next.token?.allowed_cidrs ?? []).join('\n')
}

async function load() {
  loading.value = true
  try {
    apply(await api.token())
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function create() {
  busy.value = true
  try {
    const created = await api.createToken(name.value.trim())
    secret.value = created.secret
    name.value = ''
    await load()
    toasts.ok(t('token.secretTitle'))
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

async function rotate() {
  if (!window.confirm(`${t('token.rotate')}?`)) {
    return
  }
  busy.value = true
  try {
    const created = await api.rotateToken()
    secret.value = created.secret
    await load()
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

async function revoke() {
  if (!window.confirm(`${t('token.revoke')}?`)) {
    return
  }
  busy.value = true
  try {
    await api.revokeToken()
    await load()
    toasts.ok(t('token.inactive'))
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

async function saveNetwork() {
  const list = cidrs.value
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
  busy.value = true
  try {
    token.value = await api.saveTokenNetwork(list)
    cidrs.value = (token.value.allowed_cidrs ?? []).join('\n')
    toasts.ok(t('projects.saved'))
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

async function copySecret() {
  try {
    await navigator.clipboard.writeText(secret.value)
    copied.value = true
  } catch {
    copied.value = false
  }
}

function closeSecret() {
  secret.value = ''
  copied.value = false
}

onMounted(load)
</script>

<template>
  <section class="card">
    <header>
      <h2>{{ t('token.title') }}</h2>
      <div class="spacer"></div>
      <span class="badge" :class="active ? 'ok' : ''">
        {{ active ? t('token.active') : t('token.inactive') }}
      </span>
      <button v-if="token" class="ghost" type="button" :disabled="busy" @click="rotate">
        {{ t('token.rotate') }}
      </button>
      <button v-if="token" class="danger" type="button" :disabled="busy" @click="revoke">
        {{ t('token.revoke') }}
      </button>
    </header>

    <p class="muted small">{{ t('token.subtitle') }}</p>

    <p v-if="loading" class="muted">{{ t('common.loading') }}</p>

    <template v-else>
      <form v-if="!token" class="row" @submit.prevent="create">
        <label class="field" style="flex: 1 1 220px">
          {{ t('token.name') }}
          <input v-model="name" :placeholder="t('token.title')" autocomplete="off" />
        </label>
        <button class="primary" type="submit" :disabled="busy">
          {{ t('token.create') }}
        </button>
      </form>

      <div v-else class="grid">
        <div class="field">
          {{ t('token.name') }}
          <span>{{ token.name || '—' }}</span>
        </div>
        <div class="field">
          {{ t('token.prefix') }}
          <span class="mono">{{ token.prefix }}…</span>
        </div>
        <div class="field">
          {{ t('token.created') }}
          <span class="small">{{ formatDate(token.created_at, prefs.locale) }}</span>
        </div>
        <div class="field">
          {{ t('token.rotated') }}
          <span class="small">{{ formatDate(token.rotated_at, prefs.locale) }}</span>
        </div>
        <div class="field">
          {{ t('token.lastUsed') }}
          <span class="small">
            {{ formatDate(token.last_used_at, prefs.locale) }}
            <template v-if="token.last_used_ip">· {{ token.last_used_ip }}</template>
          </span>
        </div>
        <div class="field">
          {{ t('token.createdBy') }}
          <span class="small">{{ token.created_by || '—' }}</span>
        </div>
      </div>
    </template>
  </section>

  <section v-if="token" class="card">
    <header>
      <h2>{{ t('token.network') }}</h2>
      <div class="spacer"></div>
      <button type="button" :disabled="busy" @click="saveNetwork">{{ t('common.save') }}</button>
    </header>

    <label class="field">
      {{ t('token.cidrs') }}
      <textarea v-model="cidrs" class="mono" spellcheck="false" placeholder="203.0.113.0/24"></textarea>
    </label>
    <p class="muted small">{{ t('token.cidrsHint') }}</p>

    <template v-if="state?.global_allowlist?.length">
      <p class="field">
        {{ t('token.globalAllowlist') }}
        <span class="mono small">{{ state.global_allowlist.join(' · ') }}</span>
      </p>
    </template>
  </section>

  <div v-if="secret" class="modal" role="dialog" aria-modal="true">
    <div class="modal-card">
      <h2>{{ t('token.secretTitle') }}</h2>
      <p class="notice warn">{{ t('token.secretWarning') }}</p>
      <code class="secret">{{ secret }}</code>
      <div class="row">
        <button type="button" @click="copySecret">
          {{ copied ? t('common.copied') : t('common.copy') }}
        </button>
        <div class="spacer"></div>
        <button class="primary" type="button" @click="closeSecret">{{ t('common.close') }}</button>
      </div>
    </div>
  </div>
</template>
