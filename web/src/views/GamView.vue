<script setup lang="ts">
// GAM binary lifecycle: what is installed, what is new, and how to switch.
import { Download, RefreshCw } from '@lucide/vue';
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatBytes, formatDateTime } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { GamInfo } from '@/types';

const { t, locale } = useI18n();
const toast = useToastStore();

const info = ref<GamInfo | null>(null);
const loading = ref(true);
const error = ref('');
const updating = ref(false);
const activating = ref('');
let timer: number | null = null;

const progress = computed(() => {
  const value = info.value?.progress;
  if (!value) {
    return 0;
  }
  if (value.total <= 0) {
    return 0;
  }
  return Math.min(100, Math.round((value.downloaded / value.total) * 100));
});

async function load(): Promise<void> {
  try {
    info.value = await api.gam.info();
    error.value = '';
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function update(version: string): Promise<void> {
  if (!window.confirm(t('gam.updateConfirm', { version }))) {
    return;
  }
  updating.value = true;
  try {
    await api.gam.update(version);
    toast.success(t('gam.updated', { version }));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    updating.value = false;
    await load();
  }
}

async function activate(version: string): Promise<void> {
  if (!window.confirm(t('gam.activateConfirm', { version }))) {
    return;
  }
  activating.value = version;
  try {
    await api.gam.activate(version);
    toast.success(t('gam.activated', { version }));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    activating.value = '';
    await load();
  }
}

onMounted(async () => {
  await load();
  timer = window.setInterval(load, 10_000);
});

onBeforeUnmount(() => {
  if (timer !== null) {
    window.clearInterval(timer);
  }
});
</script>

<template>
  <div>
    <PageHeader :title="t('gam.title')" :subtitle="t('gam.subtitle')">
      <template #actions>
        <button
          type="button"
          class="inline-flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm hover:bg-accent"
          @click="load"
        >
          <RefreshCw class="h-4 w-4" aria-hidden="true" />
          {{ t('common.refresh') }}
        </button>
        <button
          v-if="info?.update_available && info.latest"
          type="button"
          :disabled="updating || info.updating"
          class="inline-flex items-center gap-2 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60"
          @click="update(info.latest.version)"
        >
          <Download class="h-4 w-4" aria-hidden="true" />
          {{ t('gam.updateTo', { version: info.latest.version }) }}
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

    <template v-else-if="info">
      <div
        v-if="info.error"
        class="mb-4 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm text-warning"
      >
        {{ info.error }}
      </div>
      <div
        v-if="!info.update_check_enabled"
        class="mb-4 rounded-md border border-border bg-muted/50 px-3 py-2 text-sm text-muted-foreground"
      >
        {{ t('gam.disabledHint') }}
      </div>

      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('gam.currentVersion') }}</p>
          <p class="numeric mt-2 text-2xl font-semibold">{{ info.version || '—' }}</p>
        </div>
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('gam.latest') }}</p>
          <p class="numeric mt-2 text-2xl font-semibold">{{ info.latest?.version || '—' }}</p>
          <StatusBadge v-if="info.latest" class="mt-2" :tone="info.update_available ? 'warning' : 'success'">
            {{ info.update_available ? t('gam.updateAvailable') : t('gam.upToDate') }}
          </StatusBadge>
        </div>
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('gam.arch') }}</p>
          <p class="numeric mt-2 font-medium">{{ info.arch }}</p>
          <p class="numeric mt-1 text-xs text-muted-foreground">glibc {{ info.glibc || '—' }}</p>
        </div>
        <div class="rounded-lg border border-border bg-card p-4">
          <p class="text-sm text-muted-foreground">{{ t('gam.binary') }}</p>
          <p class="numeric mt-2 break-anywhere font-mono text-xs">{{ info.binary || '—' }}</p>
        </div>
      </div>

      <div v-if="info.updating" class="mt-4 rounded-lg border border-border bg-card p-4">
        <p class="text-sm font-medium">
          {{ t('gam.updating', { version: info.progress?.version || info.latest?.version || '' }) }}
        </p>
        <div class="mt-2 h-2 w-full overflow-hidden rounded-full bg-muted">
          <div class="h-full bg-primary transition-all" :style="{ width: `${progress}%` }" />
        </div>
        <p class="numeric mt-1 text-xs text-muted-foreground">
          {{ formatBytes(info.progress?.downloaded) }} / {{ formatBytes(info.progress?.total) }} ({{ progress }}%)
        </p>
      </div>

      <section class="mt-6 rounded-lg border border-border bg-card">
        <h2 class="border-b border-border p-4 text-sm font-semibold">{{ t('gam.installedVersions') }}</h2>
        <p v-if="info.installs.length === 0" class="p-4 text-sm text-muted-foreground">{{ t('gam.noInstalls') }}</p>
        <div v-else class="overflow-x-auto">
          <table class="w-full min-w-[40rem] text-sm">
            <thead class="bg-muted/60 text-xs uppercase tracking-wide text-muted-foreground">
              <tr>
                <th class="px-4 py-3 text-start">{{ t('gam.version') }}</th>
                <th class="px-4 py-3 text-start">{{ t('gam.source') }}</th>
                <th class="px-4 py-3 text-start">{{ t('gam.installedAt') }}</th>
                <th class="px-4 py-3 text-start">{{ t('common.status') }}</th>
                <th class="px-4 py-3 text-end">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="install in info.installs" :key="install.version" class="border-t border-border">
                <td class="numeric px-4 py-3 font-medium">{{ install.version }}</td>
                <td class="px-4 py-3">
                  {{ install.source === 'image' ? t('gam.sourceImage') : t('gam.sourceDownload') }}
                  <p class="numeric break-anywhere text-xs text-muted-foreground">{{ install.asset || install.path }}</p>
                </td>
                <td class="px-4 py-3 text-muted-foreground">{{ formatDateTime(install.installed_at, locale) }}</td>
                <td class="px-4 py-3">
                  <div class="flex flex-wrap gap-1">
                    <StatusBadge v-if="install.active" tone="success">{{ t('gam.active') }}</StatusBadge>
                    <StatusBadge :tone="install.verified ? 'success' : 'warning'">
                      {{ install.verified ? t('gam.verified') : t('gam.unverified') }}
                    </StatusBadge>
                  </div>
                </td>
                <td class="px-4 py-3 text-end">
                  <button
                    v-if="!install.active"
                    type="button"
                    :disabled="activating !== ''"
                    class="rounded-md border border-border px-2 py-1 text-xs hover:bg-accent disabled:opacity-60"
                    @click="activate(install.version)"
                  >
                    {{ activating === install.version ? t('common.loading') : t('gam.activate') }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <p v-if="info.latest?.published_at" class="mt-3 text-xs text-muted-foreground">
        {{ t('gam.publishedAt', { date: formatDateTime(info.latest.published_at, locale) }) }}
        <a :href="info.latest.url" target="_blank" rel="noreferrer noopener" class="ms-1 text-primary hover:underline">
          {{ t('gam.releaseNotes') }}
        </a>
      </p>
    </template>
  </div>
</template>
