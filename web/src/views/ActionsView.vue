<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRouter } from 'vue-router'

import TerminalPanel from '@/components/TerminalPanel.vue'
import {
  api,
  errorMessage,
  streamRun,
  type ActionView,
  type Project,
  type RunEvent,
} from '@/lib/api'
import { createTerminalOutput } from '@/lib/terminal'
import { useToastsStore } from '@/stores/toasts'

const props = defineProps<{ slug?: string }>()

const { t } = useI18n()
const router = useRouter()
const toasts = useToastsStore()

const projects = ref<Project[]>([])
const loading = ref(true)
const loadingActions = ref(false)
const actions = ref<ActionView[]>([])
const activeSlug = ref(props.slug ?? '')
const activeRun = ref<number | null>(null)
const runStatus = ref('')
const outputVisible = ref(false)

// Preprogrammed actions: one form per recipe, keyed by action id.
const actionParams = reactive<Record<string, Record<string, string>>>({})
const actionConfirmed = reactive<Record<string, boolean>>({})
const actionRunning = ref('')

const output = createTerminalOutput()
const { lines: outputLines, trimmed: outputTrimmed } = output

const project = computed(() => projects.value.find((item) => item.slug === activeSlug.value) ?? null)
const projectMissing = computed(() => !!activeSlug.value && !project.value)

let detach: (() => void) | null = null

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
  return order.map((category) => ({
    category,
    label: categoryLabel(category),
    items: groups.get(category) ?? [],
  }))
})

async function loadProjects() {
  try {
    const page = await api.projects()
    projects.value = page.items ?? []
    if (!activeSlug.value && projects.value.length) {
      activeSlug.value = projects.value[0].slug
    }
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function loadActions() {
  const slug = activeSlug.value
  if (!slug) {
    actions.value = []
    return
  }
  loadingActions.value = true
  try {
    const page = await api.actions(slug)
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
  } finally {
    loadingActions.value = false
  }
}

function select(slug: string) {
  if (!slug || slug === activeSlug.value) {
    return
  }
  activeSlug.value = slug
  void router.replace({ name: 'actions', params: { slug } })
}

function stopWatching() {
  detach?.()
  detach = null
  actionRunning.value = ''
}

function handle(event: RunEvent) {
  switch (event.type) {
    case 'stdout':
      output.append('stdout', event.data ?? '')
      break
    case 'stderr':
      output.append('stderr', event.data ?? '')
      break
    case 'meta':
      output.append('meta', event.data ?? '')
      break
    case 'end':
      stopWatching()
      runStatus.value = event.status ?? ''
      output.append(
        'meta',
        `\n[${event.status ?? ''}${event.exit_code != null ? ` · exit ${event.exit_code}` : ''}]\n`,
      )
      output.flush()
      break
    default:
      break
  }
}

function attach(id: number) {
  detach?.()
  detach = streamRun(id, 0, {
    onEvent: handle,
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
  const slug = activeSlug.value
  if (!slug) {
    return
  }
  stopWatching()
  output.reset()
  outputVisible.value = true
  activeRun.value = null
  runStatus.value = 'running'
  actionRunning.value = action.id
  output.append('meta', `$ gam ${action.id}\n`)
  output.flush()
  try {
    const run = await api.runAction(slug, action.id, {
      params: actionParams[action.id],
      confirmed: !!actionConfirmed[action.id],
    })
    activeRun.value = run.id
    runStatus.value = run.status
    output.append('meta', `#${run.id} ${run.status}\n`)
    attach(run.id)
  } catch (error) {
    toasts.error(errorMessage(error))
    output.append('stderr', `${errorMessage(error)}\n`)
    output.flush()
    actionRunning.value = ''
    runStatus.value = 'failed'
  }
}

async function cancelRun() {
  const id = activeRun.value
  if (!id) {
    return
  }
  try {
    await api.cancelRun(id)
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

function clearOutput() {
  resetRun()
}

// resetRun drops the followed run: the pane, the status and the run link all
// belong to one project's run, never to the next one.
function resetRun() {
  stopWatching()
  output.reset()
  activeRun.value = null
  runStatus.value = ''
  outputVisible.value = false
}

onBeforeUnmount(() => {
  stopWatching()
  output.dispose()
})

watch(
  activeSlug,
  (slug) => {
    if (!slug) {
      return
    }
    resetRun()
    void loadActions()
  },
  { immediate: true },
)

watch(
  () => props.slug,
  (slug) => {
    if (slug && slug !== activeSlug.value) {
      activeSlug.value = slug
    }
  },
)

void loadProjects()
</script>

<template>
  <p v-if="loading" class="muted">{{ t('common.loading') }}</p>

  <template v-else>
    <section class="card">
      <div class="section-head">
        <h2>{{ t('actions.title') }}</h2>
        <div class="spacer"></div>
        <span v-if="project" class="badge" :class="project.enabled ? 'ok' : 'fail'">
          {{ project.enabled ? t('projects.enabled') : t('projects.disabled') }}
        </span>
        <button type="button" :disabled="loadingActions || !activeSlug" @click="loadActions">
          {{ t('common.refresh') }}
        </button>
      </div>
      <p class="muted small">{{ t('actions.subtitle') }}</p>

      <p v-if="!projects.length" class="empty">{{ t('projects.empty') }}</p>

      <div v-else class="grid">
        <label class="field">
          {{ t('actions.project') }}
          <select :value="activeSlug" @change="select(($event.target as HTMLSelectElement).value)">
            <option v-if="projectMissing" :value="activeSlug">{{ activeSlug }}</option>
            <option v-for="item in projects" :key="item.slug" :value="item.slug">{{ item.slug }}</option>
          </select>
        </label>
        <div v-if="project" class="field">
          {{ t('projects.admin') }}
          <span class="mono small">{{ project.admin_email || '—' }}</span>
        </div>
      </div>

      <p v-if="projectMissing" class="notice warn small">{{ t('actions.unknownProject') }}</p>
      <p v-if="project?.warnings?.length" class="notice warn small">
        {{ project.warnings.join(' · ') }}
      </p>
      <p v-if="!loadingActions && !actions.length" class="empty">{{ t('actions.empty') }}</p>
    </section>

    <section v-for="group in categories" :key="group.category" class="card">
      <div class="section-head">
        <h2>{{ group.label }}</h2>
        <span class="badge">{{ group.items.length }}</span>
      </div>

      <div class="actions-grid">
        <article v-for="action in group.items" :key="action.id" class="action-card">
          <div class="action-head">
            <strong>{{ action.title }}</strong>
            <span class="mono small muted">{{ action.id }}</span>
          </div>

          <p class="small muted">{{ action.summary }}</p>

          <div class="action-badges">
            <span v-if="action.destructive" class="badge fail">{{ t('actions.destructive') }}</span>
            <span v-if="action.requires_raw" class="badge">{{ t('actions.requiresRaw') }}</span>
            <span v-if="action.steps?.length" class="badge">
              {{ t('actions.steps') }} · {{ action.steps.length }}
            </span>
          </div>

          <p v-if="!action.timeout_ok" class="notice warn small">
            {{ t('actions.timeoutWarning') }} {{ action.min_timeout_seconds }}s
          </p>
          <p v-if="!action.available" class="notice error small">{{ action.blocked_reason }}</p>

          <details v-if="action.steps?.length" class="action-steps-wrap">
            <summary class="small muted">{{ t('actions.steps') }}</summary>
            <ol class="action-steps mono small">
              <li v-for="(step, index) in action.steps" :key="index">
                {{ step.title }}
                <template v-if="step.delay_seconds">
                  · {{ t('actions.delay') }} {{ step.delay_seconds }}s
                </template>
              </li>
            </ol>
          </details>

          <div v-if="action.params?.length" class="action-params">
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

          <div class="action-foot">
            <label v-if="action.destructive" class="row small">
              <input
                v-model="actionConfirmed[action.id]"
                type="checkbox"
                :disabled="!action.available"
              />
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
        </article>
      </div>
    </section>

    <section v-if="outputVisible" class="card">
      <div class="section-head">
        <h2>{{ t('actions.output') }}</h2>
        <div class="spacer"></div>
        <span v-if="actionRunning" class="badge busy">{{ t('runs.live') }}</span>
        <span
          v-if="runStatus"
          class="badge"
          :class="runStatus === 'succeeded' ? 'ok' : runStatus === 'failed' ? 'fail' : ''"
        >
          {{ runStatus }}
        </span>
        <RouterLink v-if="activeRun" class="btn small" :to="`/runs/${activeRun}`">
          {{ t('actions.viewRun') }}
        </RouterLink>
        <button v-if="actionRunning" class="danger" type="button" @click="cancelRun">
          {{ t('runs.cancel') }}
        </button>
        <button class="ghost" type="button" @click="clearOutput">{{ t('console.clear') }}</button>
      </div>

      <p v-if="outputTrimmed" class="notice warn small">{{ t('actions.outputTrimmed') }}</p>

      <TerminalPanel
        :lines="outputLines"
        :empty="t('console.idle')"
        :follow-label="t('common.followOutput')"
      />
    </section>
  </template>
</template>
