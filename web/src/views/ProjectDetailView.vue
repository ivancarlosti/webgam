<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'

import TerminalPanel from '@/components/TerminalPanel.vue'
import {
  api,
  errorMessage,
  streamRun,
  type ActionView,
  type CredentialKind,
  type Project,
  type VerifyResult,
} from '@/lib/api'
import { formatDate } from '@/lib/format'
import type { TerminalLine, TerminalStream } from '@/lib/terminal'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const props = defineProps<{ slug: string }>()

const { t } = useI18n()
const router = useRouter()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const project = ref<Project | null>(null)
const loading = ref(true)
const saving = ref(false)
const verifying = ref(false)
const output = ref<TerminalLine[]>([])
const form = reactive({ admin_email: '', customer_id: '' })

// Preprogrammed actions: one form per recipe, keyed by action id.
const actions = ref<ActionView[]>([])
const actionParams = reactive<Record<string, Record<string, string>>>({})
const actionConfirmed = reactive<Record<string, boolean>>({})
const actionRunning = ref('')
const actionOutput = ref<TerminalLine[]>([])

// Danger zone.
const deleteSlug = ref('')
const deleteFiles = ref(false)
const deleting = ref(false)

let detach: (() => void) | null = null

const credentials: { kind: CredentialKind; label: string; present: () => boolean }[] = [
  { kind: 'client_secrets', label: t('projects.clientSecrets'), present: () => !!project.value?.has_client_secrets },
  { kind: 'service_account', label: t('projects.serviceAccount'), present: () => !!project.value?.has_service_account },
  { kind: 'oauth_token', label: t('projects.oauthToken'), present: () => !!project.value?.has_oauth_token },
]

function apply(view: Project) {
  project.value = view
  form.admin_email = view.admin_email
  form.customer_id = view.customer_id
}

async function load() {
  loading.value = true
  detach?.()
  detach = null
  actionRunning.value = ''
  actionOutput.value = []
  deleteSlug.value = ''
  deleteFiles.value = false
  try {
    apply(await api.project(props.slug))
    await loadActions()
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    apply(
      await api.updateProject(props.slug, {
        admin_email: form.admin_email,
        customer_id: form.customer_id,
      }),
    )
    toasts.ok(t('projects.saved'))
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    saving.value = false
  }
}

async function toggle() {
  if (!project.value) {
    return
  }
  try {
    apply(await api.updateProject(props.slug, { enabled: !project.value.enabled }))
    toasts.ok(t('projects.updated'))
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

async function upload(kind: CredentialKind, event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
    return
  }
  try {
    apply(await api.uploadCredential(props.slug, kind, await file.text()))
    toasts.ok(t('projects.updated'))
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    input.value = ''
  }
}

async function remove(kind: CredentialKind) {
  try {
    apply(await api.deleteCredential(props.slug, kind))
    toasts.ok(t('projects.updated'))
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

async function verify() {
  verifying.value = true
  output.value = [{ stream: 'meta', text: `$ ${t('projects.verify')}\n` }]
  try {
    const result: VerifyResult = await api.verifyProject(props.slug)
    if (result.stdout) {
      output.value.push({ stream: 'stdout', text: result.stdout })
    }
    if (result.stderr) {
      output.value.push({ stream: 'stderr', text: result.stderr })
    }
    if (!result.stdout && !result.stderr) {
      output.value.push({ stream: 'meta', text: `${result.error || result.exit_code}\n` })
    }
    if (result.ok) {
      toasts.ok(t('projects.verify_ok'))
    } else {
      toasts.error(t('projects.verify_failed'))
    }
  } catch (error) {
    toasts.error(errorMessage(error))
    output.value.push({ stream: 'stderr', text: `${errorMessage(error)}\n` })
  } finally {
    verifying.value = false
  }
}

// categoryLabel names an action category. Every key is spelled out so the i18n
// check sees them: a computed key would silently rot.
function categoryLabel(category: string): string {
  switch (category) {
    case 'inspect':
      return t('actions.category.inspect')
    case 'groups':
      return t('actions.category.groups')
    case 'drive':
      return t('actions.category.drive')
    case 'calendars':
      return t('actions.category.calendars')
    case 'gmail':
      return t('actions.category.gmail')
    default:
      return category
  }
}

// categories keeps the server order and groups the recipes for the page.
const categories = computed(() => {
  const order: string[] = []
  const groups = new Map<string, ActionView[]>()
  for (const action of actions.value) {
    const bucket = groups.get(action.category)
    if (bucket) {
      bucket.push(action)
      continue
    }
    groups.set(action.category, [action])
    order.push(action.category)
  }
  return order.map((category) => ({ category, label: categoryLabel(category), items: groups.get(category) ?? [] }))
})

async function loadActions() {
  try {
    const page = await api.actions(props.slug)
    for (const action of page.items) {
      if (!actionParams[action.id]) {
        const values: Record<string, string> = {}
        for (const param of action.params ?? []) {
          values[param.name] = param.default ?? ''
        }
        actionParams[action.id] = values
      }
    }
    actions.value = page.items
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

function pushAction(stream: TerminalStream, data: string) {
  if (data) {
    actionOutput.value.push({ stream, text: data })
  }
}

function attach(id: number) {
  detach?.()
  detach = streamRun(id, 0, {
    onEvent: (event) => {
      switch (event.type) {
        case 'stdout':
        case 'stderr':
        case 'meta':
          pushAction(event.type, event.data ?? '')
          break
        case 'end':
          detach?.()
          detach = null
          actionRunning.value = ''
          pushAction(
            'meta',
            `\n[${event.status ?? ''}${event.exit_code != null ? ` · exit ${event.exit_code}` : ''}]\n`,
          )
          break
        default:
          break
      }
    },
    onError: () => {
      detach = null
      actionRunning.value = ''
    },
  })
}

async function runAction(action: ActionView) {
  if (action.destructive && !actionConfirmed[action.id]) {
    toasts.error(t('actions.confirmFirst'))
    return
  }
  actionRunning.value = action.id
  actionOutput.value = [{ stream: 'meta', text: `$ gam ${action.id}\n` }]
  try {
    const run = await api.runAction(props.slug, action.id, {
      params: actionParams[action.id],
      confirmed: !!actionConfirmed[action.id],
    })
    pushAction('meta', `#${run.id} ${run.status}\n`)
    attach(run.id)
  } catch (error) {
    toasts.error(errorMessage(error))
    pushAction('stderr', `${errorMessage(error)}\n`)
    actionRunning.value = ''
  }
}

async function removeProject() {
  const current = project.value
  if (!current) {
    return
  }
  if (deleteSlug.value.trim() !== current.slug) {
    toasts.error(t('projects.deleteConfirm'))
    return
  }
  deleting.value = true
  try {
    await api.deleteProject(props.slug, { delete_files: deleteFiles.value })
    toasts.ok(t('projects.deleted'))
    await router.push('/projects')
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    deleting.value = false
  }
}

onMounted(load)
watch(() => props.slug, load)
onBeforeUnmount(() => {
  detach?.()
  detach = null
})
</script>

<template>
  <p v-if="loading" class="muted">{{ t('common.loading') }}</p>

  <template v-else-if="project">
    <section class="card">
      <header>
        <h2 class="mono">{{ project.slug }}</h2>
        <div class="spacer"></div>
        <span class="badge" :class="project.enabled ? 'ok' : ''">
          {{ project.enabled ? t('projects.enabled') : t('projects.disabled') }}
        </span>
        <button type="button" @click="toggle">
          {{ project.enabled ? t('projects.disable') : t('projects.enable') }}
        </button>
      </header>

      <p class="small muted mono">{{ project.config_dir }}</p>
      <p v-if="project.warnings?.length" class="notice warn">
        {{ project.warnings.join(' · ') }}
      </p>

      <form class="grid" @submit.prevent="save">
        <label class="field">
          {{ t('projects.admin') }}
          <input v-model="form.admin_email" type="email" autocomplete="off" />
        </label>
        <label class="field">
          {{ t('projects.customer') }}
          <input v-model="form.customer_id" autocomplete="off" />
        </label>
        <div class="row" style="align-items: end">
          <button class="primary" type="submit" :disabled="saving">
            {{ saving ? t('common.loading') : t('common.save') }}
          </button>
        </div>
      </form>
    </section>

    <section class="card">
      <header>
        <h2>{{ t('projects.credentials') }}</h2>
        <div class="spacer"></div>
        <button type="button" :disabled="verifying" @click="verify">
          {{ verifying ? t('common.loading') : t('projects.verify') }}
        </button>
      </header>

      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{{ t('projects.auth') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="credential in credentials" :key="credential.kind">
              <td class="mono small">{{ credential.label }}</td>
              <td>
                <span class="badge" :class="credential.present() ? 'ok' : ''">
                  {{ credential.present() ? t('dashboard.active') : t('projects.missing') }}
                </span>
              </td>
              <td>
                <div class="row">
                  <label class="btn small">
                    {{ t('projects.upload') }}
                    <input
                      type="file"
                      accept=".json,.txt,application/json,text/plain"
                      hidden
                      @change="upload(credential.kind, $event)"
                    />
                  </label>
                  <button
                    v-if="credential.present()"
                    class="danger small"
                    type="button"
                    @click="remove(credential.kind)"
                  >
                    {{ t('projects.remove') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <p class="muted small">
        {{ t('projects.lastSeen') }}: {{ formatDate(project.last_seen_at, prefs.locale) }}
      </p>
    </section>

    <section v-if="output.length" class="card">
      <header>
        <h2>{{ t('common.output') }}</h2>
      </header>
      <TerminalPanel :lines="output" />
    </section>

    <section class="card">
      <header>
        <h2>{{ t('actions.title') }}</h2>
      </header>
      <p class="muted small">{{ t('actions.subtitle') }}</p>

      <p v-if="!actions.length" class="empty">{{ t('actions.empty') }}</p>

      <div v-for="group in categories" :key="group.category">
        <h3>{{ group.label }}</h3>
        <div
          v-for="action in group.items"
          :key="action.id"
          style="border-top: 1px solid var(--border); padding-top: 12px; margin-bottom: 16px"
        >
          <header>
            <strong>{{ action.title }}</strong>
            <div class="spacer"></div>
            <span v-if="action.destructive" class="badge fail">{{ t('actions.destructive') }}</span>
            <span v-if="action.requires_raw" class="badge">{{ t('actions.requiresRaw') }}</span>
          </header>
          <p class="small muted">{{ action.summary }}</p>
          <p v-if="!action.timeout_ok" class="notice warn">
            {{ t('actions.timeoutWarning') }} {{ action.min_timeout_seconds }}s
          </p>
          <p v-if="!action.available" class="notice warn">{{ action.blocked_reason }}</p>

          <ol class="mono small muted">
            <li v-for="(step, index) in action.steps" :key="index">
              {{ step.title }}
              <template v-if="step.delay_seconds"> · {{ t('actions.delay') }} {{ step.delay_seconds }}s</template>
            </li>
          </ol>

          <div v-if="action.params?.length" class="grid">
            <label v-for="param in action.params" :key="param.name" class="field">
              {{ param.label }}<template v-if="param.required"> *</template>
              <input
                v-model="actionParams[action.id][param.name]"
                :type="param.kind === 'email' ? 'email' : 'text'"
                :placeholder="param.placeholder"
                :disabled="!action.available || !!actionRunning"
                autocomplete="off"
              />
              <span v-if="param.help" class="small muted">{{ param.help }}</span>
            </label>
          </div>

          <div class="row" style="align-items: center; margin-top: 8px">
            <label v-if="action.destructive" class="row small">
              <input v-model="actionConfirmed[action.id]" type="checkbox" :disabled="!action.available" />
              {{ t('actions.confirm') }}
            </label>
            <div class="spacer"></div>
            <button
              type="button"
              :class="action.destructive ? 'danger' : 'primary'"
              :disabled="!action.available || !!actionRunning"
              @click="runAction(action)"
            >
              {{ actionRunning === action.id ? t('common.loading') : t('actions.run') }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <section v-if="actionOutput.length" class="card">
      <header>
        <h2>{{ t('actions.output') }}</h2>
      </header>
      <TerminalPanel :lines="actionOutput" />
    </section>

    <section class="card">
      <header>
        <h2>{{ t('projects.dangerZone') }}</h2>
      </header>
      <p class="muted small">{{ t('projects.deleteHint') }}</p>
      <p v-if="project.enabled" class="notice warn">{{ t('projects.deleteDisabledFirst') }}</p>

      <div class="grid">
        <label class="field">
          {{ t('projects.deleteConfirm') }}
          <input
            v-model="deleteSlug"
            class="mono"
            :placeholder="project.slug"
            :disabled="project.enabled || deleting"
            autocomplete="off"
          />
        </label>
        <label class="field">
          <span class="row small">
            <input v-model="deleteFiles" type="checkbox" :disabled="project.enabled || deleting" />
            {{ t('projects.deleteFiles') }}
          </span>
          <span class="small muted">{{ t('projects.deleteFilesHint') }}</span>
        </label>
      </div>

      <div class="row" style="margin-top: 8px">
        <div class="spacer"></div>
        <button
          class="danger"
          type="button"
          :disabled="project.enabled || deleting || deleteSlug.trim() !== project.slug"
          @click="removeProject"
        >
          {{ deleting ? t('common.loading') : t('common.delete') }}
        </button>
      </div>
    </section>
  </template>
</template>
