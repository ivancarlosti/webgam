<script setup lang="ts">
// The terminal pane: monospaced, scrollable, auto-following while a run is live.
import { nextTick, ref, watch } from 'vue';

const props = withDefaults(
  defineProps<{
    text: string;
    empty?: string;
    autoScroll?: boolean;
  }>(),
  { empty: '', autoScroll: true },
);

const pane = ref<HTMLElement | null>(null);

watch(
  () => props.text,
  async () => {
    if (!props.autoScroll || !pane.value) {
      return;
    }
    await nextTick();
    pane.value.scrollTop = pane.value.scrollHeight;
  },
);
</script>

<template>
  <div ref="pane" class="terminal" role="log" aria-live="polite">
    <template v-if="text">{{ text }}</template>
    <span v-else class="text-slate-400">{{ empty }}</span>
  </div>
</template>
