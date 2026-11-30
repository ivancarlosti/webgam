<script setup lang="ts">
// Projects list: the entry point of the GAM configuration.
import { Plus, RefreshCw, Upload } from '@lucide/vue';
import { onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import ProjectForm from '@/components/ProjectForm.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatRelative } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { ProjectInput, ProjectView } from '@/types';

const { t, locale } = useI18n();
const toast = useToastStore();
const rows = ref<ProjectView[]>([]);
const loading = ref(true);
const error = ref('');
const showForm = ref(false);
const busy = ref(false);
const importing = ref(false);

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    rows.value = (await api.projects.list()).projects;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function create(payload: ProjectInput): Promise<void> {
  busy.value = true;
  try {
    await api.projects.create(payload);
    showForm.value = false;
    toast.success(t('projects.created'));
    await load();
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    busy.value = false;
  }
}

async function importSections(): Promise<void> {
  importing.value = true;
  try {
    const before = rows.value.length;
    const response = await api.projects.importSections();
    const imported = Math.max(0, response.projects.length - before);
    toast.success(t('projects.imported', { count: imported }));
    await load();
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    importing.value = false;
  }
}

function authTone(state: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (state === 'ready') return 'success';
  if (state === 'pending') return 'warning';
  if (state === 'error') return 'danger';
  return 'neutral';
}

const authLabels: Record<string, string> = {
  none: 'projects.authStateNone',
  pending: 'projects.authStatePending',
  ready: 'projects.authStateReady',
  error: 'projects.authStateError',
};

onMounted(load);
</script>

<template>
  <div>
    <PageHeader :title="t('projects.title')" :subtitle="t('projects.subtitle')">
      <template #actions>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent disabled:opacity-60"
          :disabled="importing"
          @click="importSections"
        >
          <Upload class="h-4 w-4" aria-hidden="true" />
          {{ importing ? t('common.loading') : t('projects.import') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
          @click="showForm = !showForm"
        >
          <Plus class="h-4 w-4" aria-hidden="true" />
          {{ t('projects.newProject') }}
        </button>
      </template>
    </PageHeader>

    <p class="mb-4 text-sm text-muted-foreground">{{ t('projects.importHint') }}</p>

    <section v-if="showForm" class="mb-6 rounded-lg border border-border bg-card p-4">
      <h2 class="mb-4 text-sm font-semibold">{{ t('projects.newProject') }}</h2>
      <ProjectForm :busy="busy" :submit-label="t('common.create')" @submit="create" @cancel="showForm = false" />
    </section>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p
      v-else-if="error"
      class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      {{ error }}
    </p>

    <div v-else-if="rows.length === 0" class="rounded-lg border border-dashed border-border p-6 text-center">
      <p class="font-medium">{{ t('projects.empty') }}</p>
      <p class="mt-1 text-sm text-muted-foreground">{{ t('projects.emptyHint') }}</p>
    </div>

    <div v-else class="overflow-x-auto rounded-lg border border-border">
      <table class="w-full min-w-[48rem] text-sm">
        <thead class="bg-muted/60 text-start text-xs uppercase tracking-wide text-muted-foreground">
          <tr>
            <th class="px-4 py-3 text-start">{{ t('projects.name') }}</th>
            <th class="px-4 py-3 text-start">{{ t('projects.authMode') }}</th>
            <th class="px-4 py-3 text-start">{{ t('projects.lastVerified') }}</th>
            <th class="px-4 py-3 text-end">{{ t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="project in rows" :key="project.id" class="border-t border-border align-top">
            <td class="px-4 py-3">
              <RouterLink
                :to="{ name: 'project', params: { slug: project.slug } }"
                class="font-medium text-primary hover:underline"
              >
                {{ project.name }}
              </RouterLink>
              <p class="numeric mt-1 font-mono text-xs text-muted-foreground">
                {{ project.slug }} · {{ project.domain || project.admin_email || '—' }}
              </p>
              <div class="mt-2 flex flex-wrap items-center gap-1">
                <StatusBadge :tone="project.section_exists ? 'success' : 'danger'">
                  {{ project.section_exists ? t('projects.sectionOk') : t('projects.sectionMissing') }}
                </StatusBadge>
                <StatusBadge v-if="!project.enabled">{{ t('common.disabled') }}</StatusBadge>
              </div>
            </td>
            <td class="px-4 py-3">
              <p>
                {{
                  project.auth_mode === 'service_account'
                    ? t('projects.authModeServiceAccount')
                    : t('projects.authModeOauth2')
                }}
              </p>
              <StatusBadge class="mt-2" :tone="authTone(project.auth_state)">
                {{ t(authLabels[project.auth_state] ?? 'projects.authStateNone') }}
              </StatusBadge>
            </td>
            <td class="px-4 py-3 text-muted-foreground">
              {{ project.last_verified_at ? formatRelative(project.last_verified_at, locale) : t('common.never') }}
            </td>
            <td class="px-4 py-3">
              <div class="flex flex-wrap justify-end gap-2">
                <RouterLink
                  :to="{ name: 'console', query: { project: project.slug } }"
                  class="rounded-md border border-border px-2 py-1 text-xs hover:bg-accent"
                >
                  {{ t('projects.openConsole') }}
                </RouterLink>
                <RouterLink
                  :to="{ name: 'project', params: { slug: project.slug } }"
                  class="rounded-md border border-border px-2 py-1 text-xs hover:bg-accent"
                >
                  {{ t('common.details') }}
                </RouterLink>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <button
      v-if="!loading"
      type="button"
      class="mt-4 inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
      @click="load"
    >
      <RefreshCw class="h-4 w-4" aria-hidden="true" />
      {{ t('common.refresh') }}
    </button>
  </div>
</template>
