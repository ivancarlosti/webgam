<script setup lang="ts">
// Language switcher: every language is shown in its own script.
import { useI18n } from 'vue-i18n';

import { LOCALES, setLocale } from '@/i18n';

const { locale } = useI18n();

function change(event: Event): void {
  const value = (event.target as HTMLSelectElement).value;
  setLocale(value);
}
</script>

<template>
  <label class="sr-only" for="locale-switcher">{{ $t('settings.language') }}</label>
  <select
    id="locale-switcher"
    class="h-9 rounded-md border border-border bg-background px-2 text-sm text-foreground"
    :value="locale"
    @change="change"
  >
    <option v-for="item in LOCALES" :key="item.code" :value="item.code">
      {{ item.label }}
    </option>
  </select>
</template>
