<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'

import StatusBadge from '@/components/StatusBadge.vue'
import TerminalPanel from '@/components/TerminalPanel.vue'
import { api, errorMessage, streamRun, type Run, type RunEvent } from '@/lib/api'
import { formatDate, formatDuration } from '@/lib/format'
import { createTerminalOutput, type TerminalStream } from '@/lib/terminal'
import { usePrefsStore } from '@/stores/prefs'
import { useToastsStore } from '@/stores/toasts'

const props = defineProps<{ id: string }>()

const { t } = useI18n()
const prefs = usePrefsStore()
const toasts = useToastsStore()

const run = ref<Run | null>(null)
const output = createTerminalOutput()
const { lines, trimmed: outputTrimmed } = output
const loading = ref(true)
const live = ref(false)
const input = ref('')

let detach: (() => void) | null = null

const running = computed(() => run.value?.status === 'running' || run.value?.status === 'queued')

function stop() {
  detach?.()
  detach = null
  live.value = false
}

function push(stream: TerminalStream, data: string) {
  output.append(stream, data)
}

function attach(id: number) {
  detach?.()
  live.value = true
  detach = streamRun(id, 0, {
    onEvent: (event: RunEvent) => handle(event),
    onError: () => {
      live.value = false
    },
  })
}

function handle(event: RunEvent) {
  const current = run.value
  switch (event.type) {
    case 'stdout':
      push('stdout', event.data ?? '')
      break
    case 'stderr':
      push('stderr', event.data ?? '')
      break
    case 'meta':
      push('meta', event.data ?? '')
      break
    case 'status':
      if (current && event.status) {
        current.status = event.status
      }
      break
    case 'end':
      stop()
      if (current && event.status) {
        current.status = event.status
        current.exit_code = event.exit_code ?? current.exit_code
      }
      push('meta', `\n[${event.status ?? ''}${event.exit_code != null ? ` · exit ${event.exit_code}` : ''}]\n`)
      output.flush()
      void reload()
      break
    default:
      break
  }
}

function fill(view: Run) {
  output.replace([
    { stream: 'stdout', text: view.stdout },
    { stream: 'stderr', text: view.stderr },
  ])
}

async function reload() {
  const id = Number(props.id)
  if (!Number.isFinite(id)) {
    return
  }
  try {
    const view = await api.run(id)
    run.value = view
    if (!view.status.match(/running|queued/)) {
      fill(view)
    }
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

async function load() {
  loading.value = true
  stop()
  run.value = null
  output.reset()
  const id = Number(props.id)
  if (!Number.isFinite(id)) {
    loading.value = false
    return
  }
  try {
    const view = await api.run(id)
    run.value = view
    if (view.status.match(/running|queued/)) {
      push('meta', `$ gam ${view.command}\n`)
      attach(id)
    } else {
      fill(view)
    }
  } catch (error) {
    toasts.error(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function cancel() {
  const current = run.value
  if (!current) {
    return
  }
  try {
    run.value = await api.cancelRun(current.id)
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

async function send() {
  const current = run.value
  if (!current || !input.value) {
    return
  }
  const text = `${input.value}\n`
  try {
    await api.writeRun(current.id, text)
    push('meta', text)
    input.value = ''
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

onMounted(load)
watch(() => props.id, load)
onBeforeUnmount(() => {
  stop()
  output.dispose()
})
</script>

<template>
  <p v-if="loading" class="muted">{{ t('common.loading') }}</p>

  <template v-else-if="run">
    <section class="card">
      <header>
        <h2>{{ t('runs.details') }} <span class="mono">#{{ run.id }}</span></h2>
        <div class="spacer"></div>
        <span v-if="live" class="badge busy">{{ t('runs.live') }}</span>
        <StatusBadge :status="run.status" />
        <button v-if="running" class="danger" type="button" @click="cancel">
          {{ t('runs.cancel') }}
        </button>
      </header>

      <div class="grid">
        <div class="field">
          {{ t('common.project') }}
          <RouterLink class="mono" :to="`/projects/${run.project_slug}`">{{ run.project_slug }}</RouterLink>
        </div>
        <div class="field">
          {{ t('common.command') }}
          <span class="mono small">{{ run.command }}</span>
        </div>
        <div class="field">
          {{ t('runs.exit') }}
          <span class="mono">{{ run.exit_code ?? '—' }}</span>
        </div>
        <div class="field">
          {{ t('common.duration') }}
          <span>{{ formatDuration(run.duration_ms, prefs.locale) }}</span>
        </div>
        <div class="field">
          {{ t('runs.started') }}
          <span class="small">{{ formatDate(run.started_at, prefs.locale) }}</span>
        </div>
        <div class="field">
          {{ t('runs.finished') }}
          <span class="small">{{ formatDate(run.finished_at, prefs.locale) }}</span>
        </div>
        <div class="field">
          {{ t('common.operator') }}
          <span class="small">{{ run.operator || '—' }}</span>
        </div>
        <div class="field">
          {{ t('common.source') }}
          <span class="small mono">{{ run.source }}</span>
        </div>
      </div>

      <p v-if="run.error" class="notice fail">{{ run.error }}</p>
      <p v-if="run.truncated" class="notice warn">{{ t('runs.truncated') }}</p>

      <template v-if="run.action || (run.steps && run.steps.length > 1)">
        <h3>{{ t('runs.action') }}</h3>
        <p class="small muted mono">{{ run.command }}</p>
        <ol class="mono small">
          <li v-for="(step, index) in run.steps" :key="index">
            <span>{{ step.title || step.command }}</span>
            <span class="muted"> · {{ step.command }}</span>
          </li>
        </ol>
      </template>
    </section>

    <section class="card">
      <header>
        <h2>{{ t('console.output') }}</h2>
      </header>
      <p v-if="outputTrimmed" class="notice warn small">{{ t('actions.outputTrimmed') }}</p>
      <TerminalPanel :lines="lines" :empty="t('console.idle')" :follow-label="t('common.followOutput')" />
      <form
        v-if="run.interactive && running"
        class="row"
        style="margin-top: 12px"
        @submit.prevent="send"
      >
        <input v-model="input" class="mono" :placeholder="t('console.input')" autocomplete="off" />
        <button type="submit">{{ t('console.send') }}</button>
      </form>
    </section>
  </template>
</template>
