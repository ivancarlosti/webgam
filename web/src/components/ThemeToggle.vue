<script setup lang="ts">
// Three-way theme switch: light -> dark -> system.
import { Monitor, Moon, Sun } from '@lucide/vue';
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { useThemeStore } from '@/stores/theme';

const { t } = useI18n();
const theme = useThemeStore();

const icon = computed(() => {
  if (theme.preference === 'light') return Sun;
  if (theme.preference === 'dark') return Moon;
  return Monitor;
});

const label = computed(() => {
  if (theme.preference === 'light') return t('settings.themeLight');
  if (theme.preference === 'dark') return t('settings.themeDark');
  return t('settings.themeSystem');
});
</script>

<template>
  <button
    type="button"
    class="inline-flex h-9 w-9 items-center justify-center rounded-md border border-border text-muted-foreground transition hover:bg-accent hover:text-foreground"
    :title="label"
    :aria-label="label"
    @click="theme.cycle()"
  >
    <component :is="icon" class="h-4 w-4" aria-hidden="true" />
  </button>
</template>
