<script setup lang="ts">
// Project detail: credentials, verification, jobs and the latest runs.
import { RefreshCw, Terminal, Trash2, Upload } from '@lucide/vue';
import { onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import PageHeader from '@/components/PageHeader.vue';
import ProjectForm from '@/components/ProjectForm.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import OutputTerminal from '@/components/OutputTerminal.vue';
import * as api from '@/lib/api';
import { formatRelative } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { Job, ProjectInput, ProjectView, Run, VerifyResult } from '@/types';

const props = defineProps<{ slug: string }>();
const { t, locale } = useI18n();
const router = useRouter();
const toast = useToastStore();

const project = ref<ProjectView | null>(null);
const jobsList = ref<Job[]>([]);
const recentRuns = ref<Run[]>([]);
const loading = ref(true);
const error = ref('');
const editing = ref(false);
const busy = ref(false);
const verifying = ref(false);
const uploading = ref('');
const verifyResult = ref<VerifyResult | null>(null);

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    project.value = await api.projects.get(props.slug);
    const [jobsResponse, runsResponse] = await Promise.all([
      api.jobs.listByProject(props.slug),
      api.runs.list({ project: props.slug, limit: 10 }),
    ]);
    jobsList.value = jobsResponse.jobs;
    recentRuns.value = runsResponse.runs;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function verify(): Promise<void> {
  verifying.value = true;
  try {
    verifyResult.value = await api.projects.verify(props.slug);
    if (verifyResult.value.ok) {
      toast.success(t('projects.verified'));
    } else {
      toast.error(t('projects.verifyFailed'));
    }
    project.value = await api.projects.get(props.slug);
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    verifying.value = false;
  }
}

async function save(payload: ProjectInput): Promise<void> {
  busy.value = true;
  try {
    project.value = await api.projects.update(props.slug, payload);
    editing.value = false;
    toast.success(t('projects.updated'));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    busy.value = false;
  }
}

async function remove(): Promise<void> {
  if (!window.confirm(t('projects.deleteConfirm'))) {
    return;
  }
  try {
    await api.projects.remove(props.slug);
    toast.success(t('projects.deleted'));
    await router.push({ name: 'projects' });
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

async function upload(kind: string, event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) {
    return;
  }
  uploading.value = kind;
  try {
    project.value = await api.projects.uploadCredentials(props.slug, kind, file);
    toast.success(t('projects.uploaded'));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    uploading.value = '';
    input.value = '';
  }
}

function stateTone(state: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (state === 'ready') return 'success';
  if (state === 'pending') return 'warning';
  if (state === 'error') return 'danger';
  return 'neutral';
}

function stateLabel(state: string): string {
  const labels: Record<string, string> = {
    none: 'projects.authStateNone',
    pending: 'projects.authStatePending',
    ready: 'projects.authStateReady',
    error: 'projects.authStateError',
  };
  return labels[state] ?? 'projects.authStateNone';
}

function runTone(status: string): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (status === 'succeeded') return 'success';
  if (status === 'running' || status === 'queued') return 'info';
  if (status === 'timeout') return 'warning';
  if (status === 'failed' || status === 'canceled') return 'danger';
  return 'neutral';
}

onMounted(load);
watch(() => props.slug, load);
</script>

<template>
  <div>
    <PageHeader
      :title="project?.name || props.slug"
      :subtitle="project ? `${project.slug} · ${project.domain || project.admin_email || t('projects.noDomain')}` : ''"
    >
      <template #actions>
        <RouterLink
          :to="{ name: 'console', query: { project: props.slug } }"
          class="inline-flex items-center gap-2 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
        >
          <Terminal class="h-4 w-4" aria-hidden="true" />
          {{ t('projects.openConsole') }}
        </RouterLink>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent disabled:opacity-60"
          :disabled="verifying"
          @click="verify"
        >
          <RefreshCw class="h-4 w-4" aria-hidden="true" />
          {{ verifying ? t('projects.verifying') : t('projects.verify') }}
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
    <p
      v-else-if="error"
      class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      {{ error }}
    </p>

    <template v-else-if="project">
      <div class="mb-6 flex flex-wrap items-center gap-2">
        <StatusBadge :tone="project.section_exists ? 'success' : 'danger'">
          {{ project.section_exists ? t('projects.sectionOk') : t('projects.sectionMissing') }}
        </StatusBadge>
        <StatusBadge :tone="stateTone(project.auth_state)">{{ t(stateLabel(project.auth_state)) }}</StatusBadge>
        <StatusBadge v-if="!project.enabled">{{ t('common.disabled') }}</StatusBadge>
        <StatusBadge tone="info">
          {{ project.auth_mode === 'service_account' ? t('projects.authModeServiceAccount') : t('projects.authModeOauth2') }}
        </StatusBadge>
      </div>

      <div class="grid gap-6 lg:grid-cols-2">
        <section class="rounded-lg border border-border bg-card p-4">
          <div class="mb-3 flex items-center justify-between">
            <h2 class="text-sm font-semibold">{{ t('projects.detailsTitle') }}</h2>
            <button type="button" class="text-sm text-primary hover:underline" @click="editing = !editing">
              {{ editing ? t('common.cancel') : t('common.edit') }}
            </button>
          </div>

          <ProjectForm
            v-if="editing"
            :project="project"
            :busy="busy"
            :submit-label="t('common.save')"
            @submit="save"
            @cancel="editing = false"
          />
          <dl v-else class="space-y-2 text-sm">
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.slug') }}</dt>
              <dd class="numeric font-mono">{{ project.slug }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.domain') }}</dt>
              <dd>{{ project.domain || '—' }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.customerId') }}</dt>
              <dd class="numeric">{{ project.customer_id || '—' }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.adminEmail') }}</dt>
              <dd class="break-anywhere">{{ project.admin_email || '—' }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.configDir') }}</dt>
              <dd class="numeric break-anywhere text-xs">{{ project.config_dir }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.lastVerified') }}</dt>
              <dd>{{ project.last_verified_at ? formatRelative(project.last_verified_at, locale) : t('common.never') }}</dd>
            </div>
            <div class="flex justify-between gap-4">
              <dt class="text-muted-foreground">{{ t('projects.lastVerifyStatus') }}</dt>
              <dd>{{ project.last_verify_status || '—' }}</dd>
            </div>
          </dl>
        </section>

        <section class="rounded-lg border border-border bg-card p-4">
          <h2 class="mb-3 text-sm font-semibold">{{ t('projects.credentialsTitle') }}</h2>
          <div class="space-y-4">
            <div>
              <div class="mb-1 flex items-center justify-between gap-2">
                <p class="text-sm font-medium">{{ t('projects.clientSecrets') }}</p>
                <StatusBadge :tone="project.has_client_secrets ? 'success' : 'neutral'">
                  {{ project.has_client_secrets ? t('projects.filePresent') : t('projects.fileMissing') }}
                </StatusBadge>
              </div>
              <p class="mb-2 text-xs text-muted-foreground">{{ t('projects.clientSecretsHint') }}</p>
              <label class="inline-flex cursor-pointer items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent">
                <Upload class="h-4 w-4" aria-hidden="true" />
                {{ uploading === 'client_secrets' ? t('common.saving') : t('projects.upload') }}
                <input
                  type="file"
                  accept="application/json,.json"
                  class="sr-only"
                  :disabled="uploading !== ''"
                  @change="upload('client_secrets', $event)"
                />
              </label>
            </div>
            <div>
              <div class="mb-1 flex items-center justify-between gap-2">
                <p class="text-sm font-medium">{{ t('projects.serviceAccount') }}</p>
                <StatusBadge :tone="project.has_service_account ? 'success' : 'neutral'">
                  {{ project.has_service_account ? t('projects.filePresent') : t('projects.fileMissing') }}
                </StatusBadge>
              </div>
              <p class="mb-2 text-xs text-muted-foreground">{{ t('projects.serviceAccountHint') }}</p>
              <label class="inline-flex cursor-pointer items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent">
                <Upload class="h-4 w-4" aria-hidden="true" />
                {{ uploading === 'service_account' ? t('common.saving') : t('projects.upload') }}
                <input
                  type="file"
                  accept="application/json,.json"
                  class="sr-only"
                  :disabled="uploading !== ''"
                  @change="upload('service_account', $event)"
                />
              </label>
            </div>
            <div class="flex items-center justify-between gap-2 border-t border-border pt-3 text-sm">
              <span class="text-muted-foreground">{{ t('projects.tokenFile') }}</span>
              <StatusBadge :tone="project.has_token ? 'success' : 'neutral'">
                {{ project.has_token ? t('projects.filePresent') : t('projects.fileMissing') }}
              </StatusBadge>
            </div>
          </div>
        </section>
      </div>

      <section v-if="verifyResult" class="mt-6 rounded-lg border border-border bg-card p-4">
        <h2 class="mb-3 text-sm font-semibold">{{ t('projects.verifyOutput') }}</h2>
        <OutputTerminal :text="verifyResult.output" :empty="t('console.emptyOutput')" />
        <p class="mt-2 text-xs text-muted-foreground">
          {{ t('projects.verifyReported', { version: verifyResult.version || '—', section: verifyResult.section || '—' }) }}
        </p>
      </section>

      <section class="mt-6 rounded-lg border border-border bg-card">
        <div class="flex items-center justify-between gap-2 border-b border-border p-4">
          <h2 class="text-sm font-semibold">{{ t('projects.jobsTitle') }}</h2>
          <RouterLink :to="{ name: 'jobs', query: { project: project.slug } }" class="text-sm text-primary hover:underline">
            {{ t('projects.newJob') }}
          </RouterLink>
        </div>
        <p v-if="jobsList.length === 0" class="p-4 text-sm text-muted-foreground">{{ t('jobs.empty') }}</p>
        <ul v-else class="divide-y divide-border">
          <li v-for="job in jobsList" :key="job.id" class="flex flex-wrap items-center justify-between gap-2 p-4">
            <div>
              <RouterLink :to="{ name: 'job-edit', params: { id: job.id } }" class="font-medium text-primary hover:underline">
                {{ job.name }}
              </RouterLink>
              <p class="numeric mt-1 font-mono text-xs text-muted-foreground">{{ job.command }}</p>
            </div>
            <div class="flex items-center gap-2">
              <StatusBadge v-if="!job.enabled">{{ t('common.disabled') }}</StatusBadge>
              <StatusBadge :tone="runTone(job.last_status)">
                {{ job.last_status ? t(`runs.status.${job.last_status}`) : t('common.never') }}
              </StatusBadge>
            </div>
          </li>
        </ul>
      </section>

      <section class="mt-6 rounded-lg border border-border bg-card">
        <div class="flex items-center justify-between gap-2 border-b border-border p-4">
          <h2 class="text-sm font-semibold">{{ t('projects.runsTitle') }}</h2>
          <RouterLink :to="{ name: 'runs', query: { project: project.slug } }" class="text-sm text-primary hover:underline">
            {{ t('runs.viewAll') }}
          </RouterLink>
        </div>
        <p v-if="recentRuns.length === 0" class="p-4 text-sm text-muted-foreground">{{ t('runs.empty') }}</p>
        <ul v-else class="divide-y divide-border">
          <li v-for="run in recentRuns" :key="run.id" class="flex flex-wrap items-center justify-between gap-2 p-4">
            <div>
              <RouterLink :to="{ name: 'run', params: { id: run.id } }" class="font-medium text-primary hover:underline">
                #{{ run.id }}
              </RouterLink>
              <p class="numeric mt-1 font-mono text-xs text-muted-foreground">{{ run.argv.join(' ') }}</p>
            </div>
            <div class="flex items-center gap-2">
              <StatusBadge :tone="runTone(run.status)">{{ t(`runs.status.${run.status}`) }}</StatusBadge>
              <span class="text-xs text-muted-foreground">{{ formatRelative(run.created_at, locale) }}</span>
            </div>
          </li>
        </ul>
      </section>
    </template>
  </div>
</template>
