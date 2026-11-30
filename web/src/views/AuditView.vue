<script setup lang="ts">
// Audit log: every state-changing action, newest first.
import { onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import * as api from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import type { AuditEntry, ProjectView } from '@/types';

const { t, locale } = useI18n();

const entries = ref<AuditEntry[]>([]);
const projects = ref<ProjectView[]>([]);
const total = ref(0);
const loading = ref(true);
const error = ref('');
const project = ref('');
const action = ref('');
const limit = 50;
const offset = ref(0);

const actions = [
  'auth.login',
  'auth.login_failed',
  'auth.logout',
  'project.create',
  'project.update',
  'project.delete',
  'project.verify',
  'project.credentials',
  'project.import',
  'run.start',
  'run.finish',
  'run.cancel',
  'run.input',
  'job.create',
  'job.update',
  'job.delete',
  'job.run',
  'settings.update',
  'token.create',
  'token.revoke',
  'gam.update',
  'gam.activate',
];

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    const response = await api.audit.list({
      project: project.value || undefined,
      action: action.value || undefined,
      limit,
      offset: offset.value,
    });
    entries.value = response.entries;
    total.value = response.total;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

function applyFilters(): void {
  offset.value = 0;
  void load();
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
    <PageHeader :title="t('audit.title')" :subtitle="t('audit.subtitle')" />

    <div class="mb-4 flex flex-wrap items-end gap-3">
      <div>
        <label for="audit-project" class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('audit.project') }}</label>
        <select id="audit-project" v-model="project" class="rounded-md border border-input bg-background px-3 py-2 text-sm" @change="applyFilters">
          <option value="">{{ t('common.all') }}</option>
          <option v-for="item in projects" :key="item.slug" :value="item.slug">{{ item.name }}</option>
        </select>
      </div>
      <div>
        <label for="audit-action" class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('audit.action') }}</label>
        <select id="audit-action" v-model="action" class="rounded-md border border-input bg-background px-3 py-2 text-sm" @change="applyFilters">
          <option value="">{{ t('common.all') }}</option>
          <option v-for="item in actions" :key="item" :value="item">{{ item }}</option>
        </select>
      </div>
      <button type="button" class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent" @click="load">
        {{ t('common.refresh') }}
      </button>
      <p class="numeric ms-auto text-xs text-muted-foreground">{{ t('common.total', { count: total }) }}</p>
    </div>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p v-else-if="error" class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {{ error }}
    </p>
    <div v-else-if="entries.length === 0" class="rounded-lg border border-dashed border-border p-6 text-center">
      <p class="font-medium">{{ t('audit.empty') }}</p>
    </div>

    <ul v-else class="space-y-2">
      <li v-for="entry in entries" :key="entry.id" class="rounded-lg border border-border bg-card p-3 text-sm">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <span class="numeric font-mono text-xs">{{ entry.action }}</span>
            <span v-if="entry.project_slug" class="text-muted-foreground">· {{ entry.project_slug }}</span>
            <span v-if="entry.target" class="break-anywhere text-muted-foreground">· {{ entry.target }}</span>
          </div>
          <span class="text-xs text-muted-foreground">{{ formatDateTime(entry.at, locale) }}</span>
        </div>
        <p class="mt-1 text-xs text-muted-foreground">
          {{ entry.operator || '—' }} <span v-if="entry.client_ip" class="numeric">· {{ entry.client_ip }}</span>
        </p>
        <details v-if="entry.detail" class="mt-2">
          <summary class="cursor-pointer text-xs text-primary">{{ t('audit.details') }}</summary>
          <pre class="numeric mt-1 overflow-x-auto rounded bg-muted/50 p-2 font-mono text-xs">{{ entry.detail }}</pre>
        </details>
      </li>
    </ul>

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
