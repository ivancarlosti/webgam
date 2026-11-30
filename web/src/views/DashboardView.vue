<script setup lang="ts">
// Dashboard: the counters, the last run and the shortcuts.
import { FolderKanban, Terminal } from '@lucide/vue';
import { onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatDuration, formatRelative } from '@/lib/format';
import type { DashboardResponse } from '@/types';

const { t, locale } = useI18n();
const data = ref<DashboardResponse | null>(null);
const loading = ref(true);
const error = ref('');

onMounted(async () => {
  try {
    data.value = await api.dashboard.load();
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
});

function runTone(status: string): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (status === 'succeeded') return 'success';
  if (status === 'running' || status === 'queued') return 'info';
  if (status === 'timeout') return 'warning';
  if (status === 'failed' || status === 'canceled') return 'danger';
  return 'neutral';
}
</script>

<template>
  <div>
    <PageHeader :title="t('dashboard.title')" :subtitle="t('dashboard.subtitle')">
      <template #actions>
        <RouterLink :to="{ name: 'projects' }" class="inline-flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent">
          <FolderKanban class="h-4 w-4" aria-hidden="true" />
          {{ t('dashboard.projectsAction') }}
        </RouterLink>
        <RouterLink :to="{ name: 'console' }" class="inline-flex items-center gap-2 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90">
          <Terminal class="h-4 w-4" aria-hidden="true" />
          {{ t('dashboard.consoleAction') }}
        </RouterLink>
      </template>
    </PageHeader>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p v-else-if="error" class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {{ error }}
    </p>

    <template v-else-if="data">
      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('dashboard.projects') }}</p>
          <p class="numeric mt-2 text-2xl font-semibold">{{ data.stats.projects }}</p>
        </div>
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('dashboard.runs24h') }}</p>
          <p class="numeric mt-2 text-2xl font-semibold">{{ data.stats.runs_24h }}</p>
        </div>
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('dashboard.failures24h') }}</p>
          <p class="numeric mt-2 text-2xl font-semibold" :class="data.stats.failures_24h > 0 ? 'text-destructive' : ''">
            {{ data.stats.failures_24h }}
          </p>
        </div>
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('dashboard.activeRuns') }}</p>
          <p class="numeric mt-2 text-2xl font-semibold">{{ data.stats.active_runs }}</p>
        </div>
      </div>

      <div class="mt-6 grid gap-4 lg:grid-cols-2">
        <section class="rounded-lg border border-border bg-card p-4">
          <h2 class="mb-3 text-sm font-semibold">{{ t('dashboard.lastRun') }}</h2>
          <p v-if="!data.stats.last_run" class="text-sm text-muted-foreground">{{ t('dashboard.noRuns') }}</p>
          <template v-else>
            <div class="flex items-center justify-between gap-2">
              <RouterLink :to="{ name: 'run', params: { id: data.stats.last_run.id } }" class="font-medium text-primary hover:underline">
                #{{ data.stats.last_run.id }} · {{ data.stats.last_run.project_slug }}
              </RouterLink>
              <StatusBadge :tone="runTone(data.stats.last_run.status)">
                {{ t(`runs.status.${data.stats.last_run.status}`) }}
              </StatusBadge>
            </div>
            <p class="numeric mt-2 font-mono text-xs text-muted-foreground">
              {{ data.stats.last_run.argv.join(' ') }}
            </p>
            <p class="mt-2 text-xs text-muted-foreground">
              {{ formatRelative(data.stats.last_run.created_at, locale) }} ·
              {{ formatDuration(data.stats.last_run.duration_ms, locale) }}
            </p>
          </template>
        </section>

        <section class="rounded-lg border border-border bg-card p-4">
          <h2 class="mb-3 text-sm font-semibold">{{ t('dashboard.runtime') }}</h2>
          <dl class="space-y-2 text-sm">
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('dashboard.gamVersion') }}</dt>
              <dd class="numeric font-medium">{{ data.gam_version || '—' }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('dashboard.jobs') }}</dt>
              <dd class="numeric font-medium">{{ data.stats.jobs }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('dashboard.nextJob') }}</dt>
              <dd class="font-medium">{{ data.stats.next_job_at ? formatRelative(data.stats.next_job_at, locale) : t('common.never') }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('dashboard.version') }}</dt>
              <dd class="numeric font-medium">{{ data.version }}</dd>
            </div>
          </dl>
          <RouterLink :to="{ name: 'gam' }" class="mt-4 inline-flex items-center gap-2 text-sm text-primary hover:underline">
            {{ t('dashboard.gamAction') }}
          </RouterLink>
        </section>
      </div>

      <section v-if="data.stats.projects === 0" class="mt-6 rounded-lg border border-dashed border-border p-6 text-center">
        <p class="font-medium">{{ t('dashboard.setupTitle') }}</p>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('dashboard.setupHint') }}</p>
        <RouterLink :to="{ name: 'projects' }" class="mt-3 inline-flex items-center gap-2 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90">
          {{ t('dashboard.projectsAction') }}
        </RouterLink>
      </section>
    </template>
  </div>
</template>
