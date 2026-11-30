<script setup lang="ts">
// Settings: the defaults an administrator can change without a restart.
import { onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import * as api from '@/lib/api';
import type { SettingsLimits } from '@/lib/api';
import { useToastStore } from '@/stores/toast';
import type { SettingsValues } from '@/types';

const { t } = useI18n();
const toast = useToastStore();

const limits = ref<SettingsLimits | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref('');

const form = reactive<SettingsValues>({
  default_locale: 'en-US',
  default_theme: 'system',
  run_timeout_minutes: 30,
  interactive_timeout_minutes: 15,
  max_concurrent_runs: 2,
  max_output_kb: 2048,
  retention_days: 30,
  allow_raw_commands: true,
  update_check_enabled: true,
});

onMounted(async () => {
  try {
    const response = await api.settings.get();
    Object.assign(form, response.values);
    limits.value = response.limits;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
});

async function save(): Promise<void> {
  busy.value = true;
  try {
    Object.assign(form, await api.settings.update({ ...form }));
    toast.success(t('settings.saved'));
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div>
    <PageHeader :title="t('settings.title')" :subtitle="t('settings.subtitle')" />

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p
      v-else-if="error"
      class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      {{ error }}
    </p>

    <form v-else class="space-y-6" @submit.prevent="save">
      <section class="rounded-lg border border-border bg-card p-4">
        <h2 class="mb-4 text-sm font-semibold">{{ t('settings.appearance') }}</h2>
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label for="settings-locale" class="mb-1 block text-sm font-medium">{{ t('settings.defaultLocale') }}</label>
            <select id="settings-locale" v-model="form.default_locale" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm">
              <option v-for="code in limits?.locales ?? []" :key="code" :value="code">{{ code }}</option>
            </select>
            <p class="mt-1 text-xs text-muted-foreground">{{ t('settings.languageHint') }}</p>
          </div>
          <div>
            <label for="settings-theme" class="mb-1 block text-sm font-medium">{{ t('settings.defaultTheme') }}</label>
            <select id="settings-theme" v-model="form.default_theme" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm">
              <option value="light">{{ t('settings.themeLight') }}</option>
              <option value="dark">{{ t('settings.themeDark') }}</option>
              <option value="system">{{ t('settings.themeSystem') }}</option>
            </select>
          </div>
        </div>
      </section>

      <section class="rounded-lg border border-border bg-card p-4">
        <h2 class="mb-4 text-sm font-semibold">{{ t('settings.runtime') }}</h2>
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label for="settings-run-timeout" class="mb-1 block text-sm font-medium">{{ t('settings.runTimeout') }}</label>
            <input id="settings-run-timeout" v-model.number="form.run_timeout_minutes" type="number" min="1" max="1440" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
          </div>
          <div>
            <label for="settings-interactive-timeout" class="mb-1 block text-sm font-medium">{{ t('settings.interactiveTimeout') }}</label>
            <input id="settings-interactive-timeout" v-model.number="form.interactive_timeout_minutes" type="number" min="1" max="1440" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
          </div>
          <div>
            <label for="settings-concurrency" class="mb-1 block text-sm font-medium">{{ t('settings.maxConcurrentRuns') }}</label>
            <input id="settings-concurrency" v-model.number="form.max_concurrent_runs" type="number" min="1" :max="limits?.max_concurrent_runs ?? 16" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('settings.ceiling', { value: limits?.max_concurrent_runs ?? 16 }) }}</p>
          </div>
          <div>
            <label for="settings-output" class="mb-1 block text-sm font-medium">{{ t('settings.maxOutputKb') }}</label>
            <input id="settings-output" v-model.number="form.max_output_kb" type="number" min="64" :max="limits?.max_output_kb ?? 65536" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
            <p class="mt-1 text-xs text-muted-foreground">{{ t('settings.ceiling', { value: limits?.max_output_kb ?? 65536 }) }}</p>
          </div>
          <div>
            <label for="settings-retention" class="mb-1 block text-sm font-medium">{{ t('settings.retentionDays') }}</label>
            <input id="settings-retention" v-model.number="form.retention_days" type="number" min="1" max="3650" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" />
          </div>
        </div>

        <div class="mt-4 space-y-3">
          <label class="flex items-start gap-2 text-sm" :class="limits && !limits.allow_raw_commands ? 'opacity-60' : ''">
            <input v-model="form.allow_raw_commands" type="checkbox" :disabled="limits ? !limits.allow_raw_commands : false" class="mt-0.5 h-4 w-4 rounded border-input" />
            <span>
              {{ t('settings.allowRawCommands') }}
              <span class="block text-xs text-muted-foreground">{{ t('settings.allowRawCommandsHint') }}</span>
            </span>
          </label>
          <label class="flex items-start gap-2 text-sm" :class="limits && !limits.update_check ? 'opacity-60' : ''">
            <input v-model="form.update_check_enabled" type="checkbox" :disabled="limits ? !limits.update_check : false" class="mt-0.5 h-4 w-4 rounded border-input" />
            <span>
              {{ t('settings.updateCheck') }}
              <span class="block text-xs text-muted-foreground">{{ t('settings.updateCheckHint') }}</span>
            </span>
          </label>
          <p v-if="limits && (!limits.allow_raw_commands || !limits.update_check)" class="text-xs text-muted-foreground">
            {{ t('settings.lockedByEnv') }}
          </p>
        </div>
      </section>

      <div class="flex justify-end">
        <button type="submit" :disabled="busy" class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60">
          {{ busy ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>
  </div>
</template>
