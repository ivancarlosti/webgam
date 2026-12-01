<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { api, errorMessage, type TokenView } from '@/lib/api'
import { formatDate } from '@/lib/format'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const tokens = ref<TokenView[]>([])
// Revoked rows stay in the list, so the badge counts the usable ones only.
const activeCount = computed(() => tokens.value.filter((token) => token.active).length)
const loading = ref(true)
const busy = ref(false)
const secret = ref('')
const copied = ref(false)

// One panel creates and edits: editingID holds the token being edited and stays
// null while a new one is being created.
const formOpen = ref(false)
const editingID = ref<number | null>(null)
const form = ref({ name: '', labels: '', cidrs: '' })

// listOf turns the text of a field into the list the API expects.
function listOf(raw: string, separator: string): string[] {
  return raw
    .split(separator)
    .map((entry) => entry.trim())
    .filter((entry) => entry.length > 0)
}

async function load() {
  loading.value = true
  try {
    tokens.value = (await api.token()).items ?? []
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingID.value = null
  form.value = { name: '', labels: '', cidrs: '' }
  formOpen.value = true
}

function openEdit(token: TokenView) {
  editingID.value = token.id
  form.value = {
    name: token.name,
    labels: (token.labels ?? []).join(', '),
    cidrs: (token.allowed_cidrs ?? []).join('\n'),
  }
  formOpen.value = true
}

function closeForm() {
  formOpen.value = false
  editingID.value = null
}

async function submit() {
  const target = editingID.value
  busy.value = true
  const payload = {
    name: form.value.name.trim(),
    labels: listOf(form.value.labels, ','),
    allowed_cidrs: listOf(form.value.cidrs, '\n'),
  }
  try {
    if (target === null) {
      secret.value = (await api.createToken(payload)).secret
    } else {
      await api.updateToken(target, payload)
      toasts.ok(t('token.updated'))
    }
    closeForm()
    await load()
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

async function rotate(token: TokenView) {
  if (!window.confirm(`${t('token.rotate')} — ${token.name}?`)) {
    return
  }
  busy.value = true
  try {
    secret.value = (await api.rotateToken(token.id)).secret
    await load()
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    busy.value = false
  }
}

async function remove(token: TokenView) {
  if (!window.confirm(`${t('token.deleteConfirm')}\n\n${token.name}`)) {
    return
  }
  busy.value = true
  try {
    await api.revokeToken(token.id)
    if (editingID.value === token.id) {
      closeForm()
    }
    await load()
    toasts.ok(t('token.deleted'))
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
      <span class="badge" :class="activeCount ? 'ok' : ''">{{ activeCount }}</span>
      <button class="primary" type="button" :disabled="busy" @click="openCreate">
        {{ t('token.add') }}
      </button>
    </header>

    <p class="muted small">{{ t('token.subtitle') }}</p>

    <p v-if="loading" class="muted">{{ t('common.loading') }}</p>
    <p v-else-if="!tokens.length" class="empty">{{ t('token.empty') }}</p>
    <div v-else class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>{{ t('token.name') }}</th>
            <th>{{ t('token.labels') }}</th>
            <th>{{ t('token.prefix') }}</th>
            <th>{{ t('token.created') }}</th>
            <th>{{ t('token.lastUsed') }}</th>
            <th>{{ t('token.network') }}</th>
            <th>{{ t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="token in tokens" :key="token.id" :class="{ revoked: !token.active }">
            <td>
              {{ token.name }}
              <span v-if="!token.active" class="badge">{{ t('token.revoked') }}</span>
            </td>
            <td>
              <div class="row" style="gap: 6px; flex-wrap: wrap">
                <span v-for="label in token.labels" :key="label" class="badge">{{ label }}</span>
                <span v-if="!token.labels?.length" class="muted small">{{ t('token.noLabels') }}</span>
              </div>
            </td>
            <td class="mono small">{{ token.prefix }}…</td>
            <td class="small muted">
              {{ formatDate(token.created_at, prefs.locale) }}
              <template v-if="token.created_by">
                <br />{{ token.created_by }}
              </template>
            </td>
            <td class="small muted">
              {{ formatDate(token.last_used_at, prefs.locale) }}
              <template v-if="token.last_used_ip">
                <br /><span class="mono">{{ token.last_used_ip }}</span>
              </template>
            </td>
            <td class="small mono">
              {{
                token.allowed_cidrs?.length
                  ? token.allowed_cidrs.join(' · ')
                  : t('token.anyAddress')
              }}
            </td>
            <td>
              <div v-if="token.active" class="row" style="gap: 6px">
                <button class="small" type="button" :disabled="busy" @click="openEdit(token)">
                  {{ t('common.edit') }}
                </button>
                <button class="small ghost" type="button" :disabled="busy" @click="rotate(token)">
                  {{ t('token.rotate') }}
                </button>
                <button class="small danger" type="button" :disabled="busy" @click="remove(token)">
                  {{ t('common.delete') }}
                </button>
              </div>
              <span v-else class="small muted">
                {{ formatDate(token.revoked_at, prefs.locale) }}
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>

  <section v-if="formOpen" class="card">
    <header>
      <h2>{{ editingID === null ? t('token.addTitle') : t('token.editTitle') }}</h2>
      <div class="spacer"></div>
      <button type="button" :disabled="busy" @click="closeForm">{{ t('common.cancel') }}</button>
      <button class="primary" type="button" :disabled="busy" @click="submit">
        {{ editingID === null ? t('token.create') : t('common.save') }}
      </button>
    </header>

    <div class="grid">
      <label class="field">
        {{ t('token.name') }}
        <input v-model="form.name" autocomplete="off" :placeholder="t('token.namePlaceholder')" />
      </label>
      <label class="field">
        {{ t('token.labels') }}
        <input
          v-model="form.labels"
          autocomplete="off"
          :placeholder="t('token.labelsPlaceholder')"
        />
      </label>
    </div>

    <label class="field">
      {{ t('token.cidrs') }}
      <textarea
        v-model="form.cidrs"
        class="mono"
        spellcheck="false"
        placeholder="203.0.113.0/24&#10;2001:db8::/32"
      ></textarea>
    </label>
    <p class="muted small">{{ t('token.cidrsHint') }}</p>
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
