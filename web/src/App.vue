<script setup lang="ts">
// Root component: the routed screen plus the transient toast stack.
import { useToastStore } from '@/stores/toast';

const toast = useToastStore();

const toneClass: Record<string, string> = {
  success: 'border-success/40 bg-success/10 text-success',
  error: 'border-destructive/40 bg-destructive/10 text-destructive',
  info: 'border-border bg-card text-foreground',
};
</script>

<template>
  <RouterView />
  <div
    class="pointer-events-none fixed inset-x-0 bottom-4 z-50 flex flex-col items-center gap-2 px-4"
    role="status"
    aria-live="polite"
  >
    <button
      v-for="item in toast.items"
      :key="item.id"
      type="button"
      class="pointer-events-auto w-full max-w-md rounded-lg border px-4 py-3 text-start text-sm shadow-lg backdrop-blur"
      :class="toneClass[item.kind]"
      :title="$t('common.close')"
      @click="toast.remove(item.id)"
    >
      {{ item.message }}
    </button>
  </div>
</template>
