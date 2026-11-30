<script setup lang="ts">
// Edit one scheduled job.
import { Play, Trash2 } from '@lucide/vue';
import { computed, onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatRelative } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { Job } from '@/types';

const props = defineProps<{ id: string }>();
const { t, locale } = useI18n();
const router = useRouter();
const toast = useToastStore();

const jobId = computed(() => Number(props.id));
const job = ref<Job | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref('');

const form = reactive({ name: '', command: '', interval_minutes: 60, timeout_minutes: 60, enabled: true });

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    const loaded = await api.jobs.get(jobId.value);
    job.value = loaded;
    form.name = loaded.name;
    form.command = loaded.command;
    form.interval_minutes = loaded.interval_minutes;
    form.timeout_minutes = loaded.timeout_minutes;
    form.enabled = loaded.enabled;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function save(): Promise<void> {
  busy.value = true;
  try {
    job.value = await api.jobs.update(jobId.value, { ...form });
    toast.success(t('jobs.updated'));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    busy.value = false;
  }
}

async function remove(): Promise<void> {
  if (!window.confirm(t('jobs.deleteConfirm'))) {
    return;
  }
  try {
    await api.jobs.remove(jobId.value);
    toast.success(t('jobs.deleted'));
    await router.push({ name: 'jobs' });
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

async function runNow(): Promise<void> {
  try {
    const run = await api.jobs.runNow(jobId.value);
    await router.push({ name: 'run', params: { id: run.id } });
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

function tone(status: string | undefined): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (status === 'succeeded') return 'success';
  if (status === 'running' || status === 'queued') return 'info';
  if (status === 'timeout') return 'warning';
  if (status === 'failed' || status === 'canceled') return 'danger';
  return 'neutral';
}

onMounted(load);
</script>

<template>
  <div>
    <PageHeader :title="job?.name || t('jobs.editJob')" :subtitle="job?.project_slug || ''">
      <template #actions>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent"
          @click="runNow"
        >
          <Play class="h-4 w-4" aria-hidden="true" />
          {{ t('jobs.runNow') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-destructive/50 px-3 py-2 text-sm text-destructive hover:bg-destructive/10"
          @click="remove"
        >
          <Trash2 class="h-4 w-4" aria-hidden="true" />
          {{ t('common.delete') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p v-else-if="error" class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {{ error }}
    </p>

    <template v-else-if="job">
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <StatusBadge v-if="!job.enabled">{{ t('common.disabled') }}</StatusBadge>
        <StatusBadge :tone="tone(job.last_status)">
          {{ job.last_status ? t(`runs.status.${job.last_status}`) : t('common.never') }}
        </StatusBadge>
        <span class="text-xs text-muted-foreground">
          {{ t('jobs.nextRun') }}: {{ job.next_run_at ? formatRelative(job.next_run_at, locale) : t('jobs.noNextRun') }}
        </span>
      </div>

      <form class="grid gap-4 rounded-lg border border-border bg-card p-4 sm:grid-cols-2" @submit.prevent="save">
        <div>
          <label for="edit-name" class="mb-1 block text-sm font-medium">{{ t('jobs.name') }}</label>
          <input id="edit-name" v-model="form.name" required maxlength="190" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
        </div>
        <div>
          <label for="edit-interval" class="mb-1 block text-sm font-medium">{{ t('jobs.interval') }}</label>
          <input id="edit-interval" v-model.number="form.interval_minutes" type="number" min="5" max="525600" required class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
        </div>
        <div class="sm:col-span-2">
          <label for="edit-command" class="mb-1 block text-sm font-medium">{{ t('jobs.command') }}</label>
          <textarea
            id="edit-command"
            v-model="form.command"
            rows="3"
            required
            spellcheck="false"
            class="numeric w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-sm"
          />
          <p class="mt-1 text-xs text-muted-foreground">{{ t('jobs.commandHint') }}</p>
        </div>
        <div>
          <label for="edit-timeout" class="mb-1 block text-sm font-medium">{{ t('jobs.timeout') }}</label>
          <input id="edit-timeout" v-model.number="form.timeout_minutes" type="number" min="1" max="1440" required class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
        </div>
        <label class="flex items-center gap-2 self-end pb-2 text-sm">
          <input v-model="form.enabled" type="checkbox" class="h-4 w-4 rounded border-input" />
          {{ t('jobs.enabled') }}
        </label>
        <div class="flex items-center justify-end gap-2 sm:col-span-2">
          <RouterLink :to="{ name: 'jobs' }" class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent">
            {{ t('common.back') }}
          </RouterLink>
          <button type="submit" :disabled="busy" class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60">
            {{ busy ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </form>

      <dl class="mt-4 grid gap-3 rounded-lg border border-border bg-card p-4 text-sm sm:grid-cols-2">
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('jobs.lastRun') }}</dt>
          <dd>{{ job.last_run_at ? formatRelative(job.last_run_at, locale) : t('common.never') }}</dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">{{ t('jobs.createdBy') }}</dt>
          <dd>{{ job.created_by || '—' }}</dd>
        </div>
      </dl>
    </template>
  </div>
</template>
