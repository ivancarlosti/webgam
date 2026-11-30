<script setup lang="ts">
// A small status pill: the view decides the tone, the component the styling.
defineProps<{
  tone?: 'neutral' | 'success' | 'warning' | 'danger' | 'info';
}>();
</script>

<template>
  <span
    class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-medium"
    :class="{
      'border-border bg-muted text-muted-foreground': !tone || tone === 'neutral',
      'border-success/40 bg-success/10 text-success': tone === 'success',
      'border-warning/40 bg-warning/10 text-warning': tone === 'warning',
      'border-destructive/40 bg-destructive/10 text-destructive': tone === 'danger',
      'border-primary/40 bg-primary/10 text-primary': tone === 'info',
    }"
  >
    <slot />
  </span>
</template>
