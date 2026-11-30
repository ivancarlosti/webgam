<script setup lang="ts">
// Run history: filters, paging and links to the detail view.
import { onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatDuration, formatRelative } from '@/lib/format';
import type { ProjectView, Run } from '@/types';

const { t, locale } = useI18n();
const route = useRoute();

const runs = ref<Run[]>([]);
const projects = ref<ProjectView[]>([]);
const total = ref(0);
const loading = ref(true);
const error = ref('');
const project = ref(typeof route.query.project === 'string' ? route.query.project : '');
const status = ref('');
const limit = 25;
const offset = ref(0);

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    const response = await api.runs.list({
      project: project.value || undefined,
      status: status.value || undefined,
      limit,
      offset: offset.value,
    });
    runs.value = response.runs;
    total.value = response.total;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

function resetAndLoad(): void {
  offset.value = 0;
  void load();
}

watch([project, status], resetAndLoad);

function tone(value: string): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (value === 'succeeded') return 'success';
  if (value === 'running' || value === 'queued') return 'info';
  if (value === 'timeout') return 'warning';
  if (value === 'failed' || value === 'canceled') return 'danger';
  return 'neutral';
}

onMounted(async () => {
  try {
    projects.value = (await api.projects.list()).projects;
  } catch {
    // The filter simply stays empty.
  }
  await load();
});
</script>

<template>
  <div>
    <PageHeader :title="t('runs.title')" :subtitle="t('runs.subtitle')" />

    <div class="mb-4 flex flex-wrap items-end gap-3">
      <div>
        <label for="runs-project" class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('runs.project') }}</label>
        <select id="runs-project" v-model="project" class="rounded-md border border-input bg-background px-3 py-2 text-sm">
          <option value="">{{ t('common.all') }}</option>
          <option v-for="item in projects" :key="item.slug" :value="item.slug">{{ item.name }}</option>
        </select>
      </div>
      <div>
        <label for="runs-status" class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('runs.statusLabel') }}</label>
        <select id="runs-status" v-model="status" class="rounded-md border border-input bg-background px-3 py-2 text-sm">
          <option value="">{{ t('common.all') }}</option>
          <option value="running">{{ t('runs.status.running') }}</option>
          <option value="succeeded">{{ t('runs.status.succeeded') }}</option>
          <option value="failed">{{ t('runs.status.failed') }}</option>
          <option value="canceled">{{ t('runs.status.canceled') }}</option>
          <option value="timeout">{{ t('runs.status.timeout') }}</option>
        </select>
      </div>
      <button type="button" class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent" @click="load">
        {{ t('common.refresh') }}
      </button>
      <p class="numeric ms-auto text-xs text-muted-foreground">{{ t('runs.total', { count: total }) }}</p>
    </div>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p
      v-else-if="error"
      class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      {{ error }}
    </p>
    <div v-else-if="runs.length === 0" class="rounded-lg border border-dashed border-border p-6 text-center">
      <p class="font-medium">{{ t('runs.empty') }}</p>
      <p class="mt-1 text-sm text-muted-foreground">{{ t('runs.emptyHint') }}</p>
    </div>

    <div v-else class="overflow-x-auto rounded-lg border border-border">
      <table class="w-full min-w-[52rem] text-sm">
        <thead class="bg-muted/60 text-xs uppercase tracking-wide text-muted-foreground">
          <tr>
            <th class="px-3 py-3 text-start">{{ t('runs.id') }}</th>
            <th class="px-3 py-3 text-start">{{ t('runs.project') }}</th>
            <th class="px-3 py-3 text-start">{{ t('runs.command') }}</th>
            <th class="px-3 py-3 text-start">{{ t('runs.statusLabel') }}</th>
            <th class="px-3 py-3 text-start">{{ t('runs.when') }}</th>
            <th class="px-3 py-3 text-start">{{ t('runs.duration') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="run in runs" :key="run.id" class="border-t border-border">
            <td class="px-3 py-3">
              <RouterLink :to="{ name: 'run', params: { id: run.id } }" class="numeric font-medium text-primary hover:underline">
                #{{ run.id }}
              </RouterLink>
            </td>
            <td class="px-3 py-3">
              <RouterLink :to="{ name: 'project', params: { slug: run.project_slug } }" class="hover:underline">
                {{ run.project_slug }}
              </RouterLink>
            </td>
            <td class="numeric max-w-[18rem] truncate px-3 py-3 font-mono text-xs" :title="run.argv.join(' ')">
              {{ run.argv.join(' ') }}
            </td>
            <td class="px-3 py-3">
              <StatusBadge :tone="tone(run.status)">{{ t(`runs.status.${run.status}`) }}</StatusBadge>
            </td>
            <td class="px-3 py-3 text-muted-foreground">{{ formatRelative(run.created_at, locale) }}</td>
            <td class="numeric px-3 py-3 text-muted-foreground">{{ formatDuration(run.duration_ms, locale) }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="!loading && total > limit" class="mt-4 flex items-center justify-between gap-2">
      <button
        type="button"
        class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent disabled:opacity-40"
        :disabled="offset === 0"
        @click="offset = Math.max(0, offset - limit); load()"
      >
        {{ t('common.previous') }}
      </button>
      <p class="numeric text-xs text-muted-foreground">
        {{ t('common.range', { from: offset + 1, to: Math.min(offset + limit, total), total }) }}
      </p>
      <button
        type="button"
        class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent disabled:opacity-40"
        :disabled="offset + limit >= total"
        @click="offset += limit; load()"
      >
        {{ t('common.next') }}
      </button>
    </div>
  </div>
</template>
