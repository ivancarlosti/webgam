<script setup lang="ts">
// Console: run a GAM command in one project and follow the output live.
import { Play, Square, Terminal } from '@lucide/vue';
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import OutputTerminal from '@/components/OutputTerminal.vue';
import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { useRunStream } from '@/composables/useRunStream';
import * as api from '@/lib/api';
import { formatDuration } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { ProjectView } from '@/types';

const HISTORY_KEY = 'webgam.console.history';

const { t, locale } = useI18n();
const route = useRoute();
const toast = useToastStore();

const projects = ref<ProjectView[]>([]);
const project = ref('');
const command = ref('');
const interactive = ref(false);
const starting = ref(false);
const runId = ref<number | null>(null);
const input = ref('');
const history = ref<string[]>(readHistory());

const stream = useRunStream();
const { run, text, connected } = stream;

const busy = computed(() => run.value?.status === 'running' || run.value?.status === 'queued');
const statusTone = computed(() => {
  switch (run.value?.status) {
    case 'succeeded':
      return 'success';
    case 'running':
    case 'queued':
      return 'info';
    case 'timeout':
      return 'warning';
    case 'failed':
    case 'canceled':
      return 'danger';
    default:
      return 'neutral';
  }
});

function readHistory(): string[] {
  try {
    const raw = window.localStorage.getItem(HISTORY_KEY);
    const parsed = raw ? (JSON.parse(raw) as unknown) : [];
    return Array.isArray(parsed) ? parsed.filter((item): item is string => typeof item === 'string').slice(0, 20) : [];
  } catch {
    return [];
  }
}

function pushHistory(entry: string): void {
  history.value = [entry, ...history.value.filter((item) => item !== entry)].slice(0, 20);
  try {
    window.localStorage.setItem(HISTORY_KEY, JSON.stringify(history.value));
  } catch {
    // History is a convenience only.
  }
}

onMounted(async () => {
  try {
    projects.value = (await api.projects.list()).projects;
    const requested = typeof route.query.project === 'string' ? route.query.project : '';
    project.value = projects.value.some((item) => item.slug === requested)
      ? requested
      : (projects.value[0]?.slug ?? '');
    if (typeof route.query.command === 'string') {
      command.value = route.query.command;
    }
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
});

async function start(): Promise<void> {
  if (!project.value || command.value.trim() === '') {
    return;
  }
  starting.value = true;
  try {
    const created = await api.runs.start({
      project: project.value,
      command: command.value,
      interactive: interactive.value,
    });
    runId.value = created.id;
    stream.open(created.id, created);
    pushHistory(command.value.trim());
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    starting.value = false;
  }
}

async function cancel(): Promise<void> {
  if (!runId.value) {
    return;
  }
  try {
    await api.runs.cancel(runId.value);
    toast.info(t('console.canceled'));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

async function send(): Promise<void> {
  if (!runId.value || input.value === '') {
    return;
  }
  try {
    await api.runs.input(runId.value, input.value);
    input.value = '';
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}
</script>

<template>
  <div>
    <PageHeader :title="t('console.title')" :subtitle="t('console.subtitle')" />

    <section class="rounded-lg border border-border bg-card p-4">
      <div class="grid gap-4 sm:grid-cols-2">
        <div>
          <label for="console-project" class="mb-1 block text-sm font-medium">{{ t('console.project') }}</label>
          <select
            id="console-project"
            v-model="project"
            class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
          >
            <option v-for="item in projects" :key="item.slug" :value="item.slug">
              {{ item.name }} ({{ item.slug }})
            </option>
          </select>
        </div>
        <label class="flex items-end gap-2 pb-2 text-sm">
          <input v-model="interactive" type="checkbox" class="h-4 w-4 rounded border-input" />
          <span>
            {{ t('console.interactive') }}
            <span class="block text-xs text-muted-foreground">{{ t('console.interactiveHint') }}</span>
          </span>
        </label>
      </div>

      <div class="mt-4">
        <label for="console-command" class="mb-1 block text-sm font-medium">{{ t('console.command') }}</label>
        <textarea
          id="console-command"
          v-model="command"
          rows="3"
          spellcheck="false"
          class="numeric w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-sm"
          :placeholder="t('console.commandPlaceholder')"
        />
        <p class="mt-1 text-xs text-muted-foreground">{{ t('console.commandHint') }}</p>
      </div>

      <div class="mt-4 flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60"
          :disabled="starting || busy || projects.length === 0"
          @click="start"
        >
          <Play class="h-4 w-4" aria-hidden="true" />
          {{ starting ? t('console.starting') : t('console.run') }}
        </button>
        <button
          v-if="busy"
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-destructive/50 px-4 py-2 text-sm text-destructive hover:bg-destructive/10"
          @click="cancel"
        >
          <Square class="h-4 w-4" aria-hidden="true" />
          {{ t('console.cancel') }}
        </button>
        <RouterLink
          v-if="runId"
          :to="{ name: 'run', params: { id: runId } }"
          class="text-sm text-primary hover:underline"
        >
          {{ t('console.openRun') }}
        </RouterLink>
      </div>

      <p v-if="projects.length === 0" class="mt-3 text-sm text-muted-foreground">
        {{ t('console.noProjects') }}
        <RouterLink :to="{ name: 'projects' }" class="text-primary hover:underline">{{ t('nav.projects') }}</RouterLink>
      </p>
    </section>

    <section v-if="history.length" class="mt-4">
      <p class="mb-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">{{ t('console.history') }}</p>
      <div class="flex flex-wrap gap-2">
        <button
          v-for="entry in history"
          :key="entry"
          type="button"
          class="numeric max-w-full truncate rounded-full border border-border px-3 py-1 font-mono text-xs hover:bg-accent"
          @click="command = entry"
        >
          {{ entry }}
        </button>
      </div>
    </section>

    <section v-if="runId || text" class="mt-6">
      <div class="mb-2 flex flex-wrap items-center gap-2">
        <h2 class="text-sm font-semibold">{{ t('console.output') }}</h2>
        <StatusBadge v-if="run" :tone="statusTone">{{ t(`runs.status.${run.status}`) }}</StatusBadge>
        <span v-if="run?.exit_code !== undefined" class="numeric text-xs text-muted-foreground">
          {{ t('console.exitCode') }}: {{ run.exit_code }}
        </span>
        <span v-if="run?.duration_ms" class="numeric text-xs text-muted-foreground">
          {{ formatDuration(run.duration_ms, locale) }}
        </span>
        <span v-if="connected" class="text-xs text-muted-foreground">{{ t('console.live') }}</span>
      </div>
      <OutputTerminal :text="text" :empty="t('console.emptyOutput')" />

      <form v-if="interactive && busy" class="mt-3 flex flex-wrap items-center gap-2" @submit.prevent="send">
        <label for="console-input" class="sr-only">{{ t('console.input') }}</label>
        <input
          id="console-input"
          v-model="input"
          class="numeric min-w-0 flex-1 rounded-md border border-input bg-background px-3 py-2 font-mono text-sm"
          :placeholder="t('console.inputPlaceholder')"
          autocomplete="off"
        />
        <button type="submit" class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90">
          {{ t('console.send') }}
        </button>
      </form>
      <p v-if="interactive && busy" class="mt-1 text-xs text-muted-foreground">{{ t('console.inputHint') }}</p>
    </section>

    <p v-else class="mt-6 flex items-center gap-2 text-sm text-muted-foreground">
      <Terminal class="h-4 w-4" aria-hidden="true" />
      {{ t('console.hint') }}
    </p>
  </div>
</template>
