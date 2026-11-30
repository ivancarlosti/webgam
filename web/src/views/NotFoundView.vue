<script setup lang="ts">
// 404: the route does not exist.
import { useI18n } from 'vue-i18n';

const { t } = useI18n();
</script>

<template>
  <div class="flex min-h-screen flex-col items-center justify-center gap-3 bg-background p-6 text-center">
    <p class="numeric text-5xl font-semibold text-muted-foreground">404</p>
    <h1 class="text-xl font-semibold">{{ t('notFound.title') }}</h1>
    <p class="max-w-md text-sm text-muted-foreground">{{ t('notFound.body') }}</p>
    <RouterLink :to="{ name: 'dashboard' }" class="mt-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90">
      {{ t('notFound.backHome') }}
    </RouterLink>
  </div>
</template>
