<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import StatusBadge from '@/components/StatusBadge.vue'
import TerminalPanel from '@/components/TerminalPanel.vue'
import {
  api,
  errorMessage,
  streamRun,
  type Project,
  type Run,
  type RunEvent,
} from '@/lib/api'
import { createTerminalOutput, type TerminalStream } from '@/lib/terminal'
import { useToastsStore } from '@/stores/toasts'

const { t } = useI18n()
const toasts = useToastsStore()

const projects = ref<Project[]>([])
const slug = ref('')
const command = ref('')
const interactive = ref(false)
const launching = ref(false)
const current = ref<Run | null>(null)
const output = createTerminalOutput()
const { lines, trimmed: outputTrimmed } = output
const input = ref('')

let detach: (() => void) | null = null

function append(text: string, stream: TerminalStream = 'stdout') {
  output.append(stream, text)
}

function clearOutput() {
  output.reset()
}

function attach(id: number) {
  detach?.()
  detach = streamRun(id, 0, {
    onEvent: (event: RunEvent) => {
      switch (event.type) {
        case 'stdout':
          append(event.data ?? '', 'stdout')
          break
        case 'stderr':
          append(event.data ?? '', 'stderr')
          break
        case 'status':
          append(`\n[${event.status ?? ''}]\n`, 'meta')
          break
        case 'end':
          append(`\n[${event.status ?? ''}${event.exit_code != null ? ` · exit ${event.exit_code}` : ''}]\n`, 'meta')
          output.flush()
          detach?.()
          detach = null
          void refresh()
          break
        default:
          break
      }
    },
    onError: () => append(`\n[${t('errors.network')}]\n`, 'meta'),
  })
}

async function refresh() {
  if (!current.value) {
    return
  }
  try {
    current.value = await api.run(current.value.id)
  } catch {
    // a pruned run is not worth a toast
  }
}

async function load() {
  try {
    const page = await api.projects()
    projects.value = page.items ?? []
    if (!slug.value && projects.value.length) {
      slug.value = projects.value[0].slug
    }
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

async function start() {
  if (!slug.value || launching.value) {
    return
  }
  if (!command.value.trim() && !interactive.value) {
    return
  }
  launching.value = true
  detach?.()
  detach = null
  output.reset()
  try {
    const run = await api.startRun({
      project: slug.value,
      command: command.value,
      interactive: interactive.value,
    })
    current.value = run
    append(`$ gam ${command.value || run.argv.join(' ')}\n`, 'meta')
    attach(run.id)
  } catch (error) {
    append(`${errorMessage(error)}\n`, 'stderr')
    toasts.error(errorMessage(error))
  } finally {
    launching.value = false
  }
}

async function send() {
  const run = current.value
  if (!run || !input.value) {
    return
  }
  const text = `${input.value}\n`
  try {
    await api.writeRun(run.id, text)
    append(text, 'meta')
    input.value = ''
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}

async function cancel() {
  const run = current.value
  if (!run) {
    return
  }
  try {
    current.value = await api.cancelRun(run.id)
  } catch (error) {
    toasts.error(errorMessage(error))
  }
}
onMounted(load)
onBeforeUnmount(() => {
  detach?.()
  output.dispose()
})
</script>

<template>
  <section class="card">
    <header>
      <h2>{{ t('console.title') }}</h2>
      <div class="spacer"></div>
      <StatusBadge v-if="current" :status="current.status" />
      <button v-if="current && !current.status.match(/succeeded|failed|canceled/)"
        class="danger" type="button" @click="cancel">
        {{ t('runs.cancel') }}
      </button>
    </header>

    <form class="col" @submit.prevent="start">
      <div class="grid">
        <label class="field">
          {{ t('common.project') }}
          <select v-model="slug" :disabled="!projects.length">
            <option v-if="!projects.length" value="">{{ t('projects.empty') }}</option>
            <option v-for="project in projects" :key="project.slug" :value="project.slug">
              {{ project.slug }}
            </option>
          </select>
        </label>
        <label class="field">
          {{ t('console.command') }}
          <input v-model="command" class="mono" autocomplete="off" :placeholder="t('console.hint')" />
        </label>
        <div class="row" style="align-items: end">
          <button class="primary" type="submit" :disabled="launching || !projects.length">
            {{ launching ? t('common.loading') : t('console.run') }}
          </button>
        </div>
      </div>
      <label class="row small muted">
        <input v-model="interactive" type="checkbox" style="width: auto" />
        {{ t('console.interactive') }}
      </label>
    </form>
  </section>

  <section class="card">
    <header>
      <h2>{{ t('console.output') }}</h2>
      <div class="spacer"></div>
      <button class="ghost" type="button" @click="clearOutput">{{ t('console.clear') }}</button>
    </header>
    <p v-if="outputTrimmed" class="notice warn small">{{ t('actions.outputTrimmed') }}</p>
    <TerminalPanel :lines="lines" :empty="t('console.idle')" :follow-label="t('common.followOutput')" />

    <form v-if="interactive && current" class="row" style="margin-top: 12px" @submit.prevent="send">
      <input v-model="input" class="mono" :placeholder="t('console.input')" autocomplete="off" />
      <button type="submit">{{ t('console.send') }}</button>
    </form>
  </section>
</template>
