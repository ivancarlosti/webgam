<script setup lang="ts">
// One run: the full transcript, the exit code and the interactive input.
import { Square } from '@lucide/vue';
import { computed, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import OutputTerminal from '@/components/OutputTerminal.vue';
import { useRunStream } from '@/composables/useRunStream';
import * as api from '@/lib/api';
import { formatBytes, formatDateTime, formatDuration } from '@/lib/format';
import { useToastStore } from '@/stores/toast';

const props = defineProps<{ id: string }>();
const { t, locale } = useI18n();
const toast = useToastStore();

const runId = computed(() => Number(props.id));
const loading = ref(true);
const error = ref('');
const input = ref('');
const stream = useRunStream();
const { run, text, connected } = stream;

function terminal(status: string | undefined): boolean {
  return status === 'succeeded' || status === 'failed' || status === 'canceled' || status === 'timeout';
}

function tone(status: string): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (status === 'succeeded') return 'success';
  if (status === 'running' || status === 'queued') return 'info';
  if (status === 'timeout') return 'warning';
  if (status === 'failed' || status === 'canceled') return 'danger';
  return 'neutral';
}

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    const fetched = await api.runs.get(runId.value);
    run.value = fetched;
    if (terminal(fetched.status)) {
      text.value = fetched.output ?? '';
      stream.close();
    } else {
      stream.open(runId.value, fetched);
    }
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function cancel(): Promise<void> {
  try {
    await api.runs.cancel(runId.value);
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

async function send(): Promise<void> {
  if (input.value === '') {
    return;
  }
  try {
    await api.runs.input(runId.value, input.value);
    input.value = '';
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

onMounted(load);
watch(runId, load);
</script>

<template>
  <div>
    <PageHeader :title="run ? `#${run.id} · ${run.project_slug}` : `#${props.id}`" :subtitle="run ? run.argv.join(' ') : ''">
      <template #actions>
        <button
          v-if="run && !terminal(run.status)"
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-destructive/50 px-3 py-2 text-sm text-destructive hover:bg-destructive/10"
          @click="cancel"
        >
          <Square class="h-4 w-4" aria-hidden="true" />
          {{ t('common.cancel') }}
        </button>
        <RouterLink
          v-if="run"
          :to="{ name: 'project', params: { slug: run.project_slug } }"
          class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent"
        >
          {{ t('runs.openProject') }}
        </RouterLink>
      </template>
    </PageHeader>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p
      v-else-if="error"
      class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      {{ error }}
    </p>

    <template v-else-if="run">
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <StatusBadge :tone="tone(run.status)">{{ t(`runs.status.${run.status}`) }}</StatusBadge>
        <StatusBadge v-if="run.interactive" tone="info">{{ t('runs.interactive') }}</StatusBadge>
        <StatusBadge v-if="run.source">{{ t(`runs.source.${run.source}`) }}</StatusBadge>
        <StatusBadge v-if="run.truncated" tone="warning">{{ t('runs.truncated') }}</StatusBadge>
        <span v-if="connected" class="text-xs text-muted-foreground">{{ t('console.live') }}</span>
      </div>

      <dl class="mb-4 grid gap-3 rounded-lg border border-border bg-card p-4 text-sm sm:grid-cols-2 lg:grid-cols-3">
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('runs.operator') }}</dt>
          <dd class="break-anywhere">{{ run.operator || '—' }}</dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('runs.started') }}</dt>
          <dd>{{ formatDateTime(run.started_at ?? run.created_at, locale) }}</dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('runs.finished') }}</dt>
          <dd>{{ run.finished_at ? formatDateTime(run.finished_at, locale) : '—' }}</dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('runs.duration') }}</dt>
          <dd class="numeric">{{ formatDuration(run.duration_ms, locale) }}</dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('console.exitCode') }}</dt>
          <dd class="numeric">{{ run.exit_code ?? '—' }}</dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('runs.outputSize') }}</dt>
          <dd class="numeric">{{ formatBytes(run.output_bytes) }}</dd>
        </div>
      </dl>

      <p v-if="run.error" class="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
        {{ run.error }}
      </p>

      <OutputTerminal :text="text" :empty="t('console.emptyOutput')" />

      <form v-if="run.interactive && !terminal(run.status)" class="mt-3 flex flex-wrap items-center gap-2" @submit.prevent="send">
        <label for="run-input" class="sr-only">{{ t('console.input') }}</label>
        <input
          id="run-input"
          v-model="input"
          class="numeric min-w-0 flex-1 rounded-md border border-input bg-background px-3 py-2 font-mono text-sm"
          :placeholder="t('console.inputPlaceholder')"
          autocomplete="off"
        />
        <button type="submit" class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90">
          {{ t('console.send') }}
        </button>
      </form>
      <p v-if="run.interactive && !terminal(run.status)" class="mt-1 text-xs text-muted-foreground">
        {{ t('console.inputHint') }}
      </p>
    </template>
  </div>
</template>
