<script setup lang="ts">
// Scheduled jobs: list, create and start.
import { Play, Plus } from '@lucide/vue';
import { onMounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatRelative } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { Job, ProjectView } from '@/types';

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const toast = useToastStore();

const projects = ref<ProjectView[]>([]);
const jobs = ref<Job[]>([]);
const loading = ref(true);
const error = ref('');
const showForm = ref(false);
const busy = ref(false);
const projectFilter = ref(typeof route.query.project === 'string' ? route.query.project : '');

const form = reactive({
  project: typeof route.query.project === 'string' ? route.query.project : '',
  name: '',
  command: '',
  interval_minutes: 1440,
  timeout_minutes: 60,
  enabled: true,
});

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    jobs.value = (await api.jobs.list(projectFilter.value || undefined)).jobs;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function create(): Promise<void> {
  if (!form.project) {
    toast.error(t('jobs.selectProject'));
    return;
  }
  busy.value = true;
  try {
    await api.jobs.create(form.project, {
      name: form.name,
      command: form.command,
      interval_minutes: form.interval_minutes,
      timeout_minutes: form.timeout_minutes,
      enabled: form.enabled,
    });
    toast.success(t('jobs.created'));
    showForm.value = false;
    form.name = '';
    form.command = '';
    await load();
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    busy.value = false;
  }
}

async function runNow(job: Job): Promise<void> {
  try {
    const run = await api.jobs.runNow(job.id);
    toast.success(t('jobs.runNowStarted'));
    await router.push({ name: 'run', params: { id: run.id } });
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

function tone(status: string): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (status === 'succeeded') return 'success';
  if (status === 'running' || status === 'queued') return 'info';
  if (status === 'timeout') return 'warning';
  if (status === 'failed' || status === 'canceled') return 'danger';
  return 'neutral';
}

watch(projectFilter, load);

onMounted(async () => {
  try {
    projects.value = (await api.projects.list()).projects;
    if (!form.project) {
      form.project = projects.value[0]?.slug ?? '';
    }
  } catch {
    // The picker stays empty; creating a job then reports the real error.
  }
  await load();
});
</script>

<template>
  <div>
    <PageHeader :title="t('jobs.title')" :subtitle="t('jobs.subtitle')">
      <template #actions>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
          @click="showForm = !showForm"
        >
          <Plus class="h-4 w-4" aria-hidden="true" />
          {{ t('jobs.newJob') }}
        </button>
      </template>
    </PageHeader>

    <section v-if="showForm" class="mb-6 rounded-lg border border-border bg-card p-4">
      <h2 class="mb-4 text-sm font-semibold">{{ t('jobs.newJob') }}</h2>
      <form class="grid gap-4 sm:grid-cols-2" @submit.prevent="create">
        <div>
          <label for="job-project" class="mb-1 block text-sm font-medium">{{ t('jobs.project') }}</label>
          <select id="job-project" v-model="form.project" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm">
            <option v-for="item in projects" :key="item.slug" :value="item.slug">{{ item.name }}</option>
          </select>
        </div>
        <div>
          <label for="job-name" class="mb-1 block text-sm font-medium">{{ t('jobs.name') }}</label>
          <input id="job-name" v-model="form.name" required maxlength="190" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
        </div>
        <div class="sm:col-span-2">
          <label for="job-command" class="mb-1 block text-sm font-medium">{{ t('jobs.command') }}</label>
          <textarea
            id="job-command"
            v-model="form.command"
            rows="2"
            required
            spellcheck="false"
            class="numeric w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-sm"
            :placeholder="t('console.commandPlaceholder')"
          />
          <p class="mt-1 text-xs text-muted-foreground">{{ t('jobs.commandHint') }}</p>
        </div>
        <div>
          <label for="job-interval" class="mb-1 block text-sm font-medium">{{ t('jobs.interval') }}</label>
          <input id="job-interval" v-model.number="form.interval_minutes" type="number" min="5" max="525600" required class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
          <p class="mt-1 text-xs text-muted-foreground">{{ t('jobs.intervalHint') }}</p>
        </div>
        <div>
          <label for="job-timeout" class="mb-1 block text-sm font-medium">{{ t('jobs.timeout') }}</label>
          <input id="job-timeout" v-model.number="form.timeout_minutes" type="number" min="1" max="1440" required class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
          <p class="mt-1 text-xs text-muted-foreground">{{ t('jobs.timeoutHint') }}</p>
        </div>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="form.enabled" type="checkbox" class="h-4 w-4 rounded border-input" />
          {{ t('jobs.enabled') }}
        </label>
        <div class="flex items-center justify-end gap-2 sm:col-span-2">
          <button type="button" class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent" @click="showForm = false">
            {{ t('common.cancel') }}
          </button>
          <button type="submit" :disabled="busy" class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60">
            {{ busy ? t('common.saving') : t('common.create') }}
          </button>
        </div>
      </form>
    </section>

    <div class="mb-4 flex flex-wrap items-end gap-3">
      <div>
        <label for="jobs-filter" class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('jobs.project') }}</label>
        <select id="jobs-filter" v-model="projectFilter" class="rounded-md border border-input bg-background px-3 py-2 text-sm">
          <option value="">{{ t('common.all') }}</option>
          <option v-for="item in projects" :key="item.slug" :value="item.slug">{{ item.name }}</option>
        </select>
      </div>
      <button type="button" class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent" @click="load">
        {{ t('common.refresh') }}
      </button>
    </div>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p v-else-if="error" class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {{ error }}
    </p>
    <div v-else-if="jobs.length === 0" class="rounded-lg border border-dashed border-border p-6 text-center">
      <p class="font-medium">{{ t('jobs.empty') }}</p>
      <p class="mt-1 text-sm text-muted-foreground">{{ t('jobs.emptyHint') }}</p>
    </div>

    <ul v-else class="space-y-3">
      <li v-for="job in jobs" :key="job.id" class="rounded-lg border border-border bg-card p-4">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <RouterLink :to="{ name: 'job-edit', params: { id: job.id } }" class="font-medium text-primary hover:underline">
                {{ job.name }}
              </RouterLink>
              <StatusBadge v-if="!job.enabled">{{ t('common.disabled') }}</StatusBadge>
              <StatusBadge :tone="tone(job.last_status)">
                {{ job.last_status ? t(`runs.status.${job.last_status}`) : t('common.never') }}
              </StatusBadge>
            </div>
            <p class="numeric mt-1 break-anywhere font-mono text-xs text-muted-foreground">{{ job.command }}</p>
            <p class="mt-2 text-xs text-muted-foreground">
              {{ job.project_slug }} · {{ t('jobs.everyMinutes', { count: job.interval_minutes }) }} ·
              {{ t('jobs.nextRun') }}: {{ job.next_run_at ? formatRelative(job.next_run_at, locale) : t('jobs.noNextRun') }}
            </p>
            <p v-if="job.last_error" class="mt-1 break-anywhere text-xs text-destructive">{{ job.last_error }}</p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              class="inline-flex items-center gap-2 rounded-md border border-border px-2 py-1 text-xs hover:bg-accent"
              @click="runNow(job)"
            >
              <Play class="h-3 w-3" aria-hidden="true" />
              {{ t('jobs.runNow') }}
            </button>
            <RouterLink :to="{ name: 'job-edit', params: { id: job.id } }" class="rounded-md border border-border px-2 py-1 text-xs hover:bg-accent">
              {{ t('common.edit') }}
            </RouterLink>
          </div>
        </div>
      </li>
    </ul>
  </div>
</template>
