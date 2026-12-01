<script setup lang="ts">
import { useToastsStore } from '@/stores/toasts'

const toasts = useToastsStore()
</script>

<template>
  <div v-if="toasts.items.length" class="toasts" role="status" aria-live="polite">
    <div
      v-for="toast in toasts.items"
      :key="toast.id"
      class="toast"
      :class="toast.kind"
      @click="toasts.dismiss(toast.id)"
    >
      {{ toast.message }}
    </div>
  </div>
</template>
