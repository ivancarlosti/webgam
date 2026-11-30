<script setup lang="ts">
// About: build metadata and the link to the GAM project.
import { onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import * as api from '@/lib/api';
import { useAuthStore } from '@/stores/auth';

const { t } = useI18n();
const auth = useAuthStore();
const build = ref<{ version: string; commit: string; go: string } | null>(null);

onMounted(async () => {
  try {
    build.value = await api.system.version();
  } catch {
    build.value = auth.view?.version ?? null;
  }
});
</script>

<template>
  <div>
    <PageHeader :title="t('about.title')" :subtitle="t('about.description')" />
    <dl class="grid gap-4 rounded-lg border border-border bg-card p-4 text-sm sm:grid-cols-2">
      <div>
        <dt class="text-xs text-muted-foreground">{{ t('about.version') }}</dt>
        <dd class="numeric font-medium">{{ build?.version || '—' }}</dd>
      </div>
      <div>
        <dt class="text-xs text-muted-foreground">{{ t('about.commit') }}</dt>
        <dd class="numeric break-anywhere font-mono text-xs">{{ build?.commit || '—' }}</dd>
      </div>
      <div>
        <dt class="text-xs text-muted-foreground">{{ t('about.goVersion') }}</dt>
        <dd class="numeric">{{ build?.go || '—' }}</dd>
      </div>
      <div>
        <dt class="text-xs text-muted-foreground">{{ t('dashboard.gamVersion') }}</dt>
        <dd class="numeric font-medium">{{ auth.view?.gam_version || '—' }}</dd>
      </div>
      <div class="sm:col-span-2">
        <dt class="text-xs text-muted-foreground">{{ t('about.license') }}</dt>
        <dd>MIT</dd>
      </div>
    </dl>
    <div class="mt-4 flex flex-wrap gap-3 text-sm">
      <a href="https://github.com/GAM-team/GAM" target="_blank" rel="noreferrer noopener" class="text-primary hover:underline">
        {{ t('about.gamProject') }}
      </a>
      <a href="https://github.com/ivancarlosti/webgam" target="_blank" rel="noreferrer noopener" class="text-primary hover:underline">
        {{ t('about.source') }}
      </a>
    </div>
  </div>
</template>
