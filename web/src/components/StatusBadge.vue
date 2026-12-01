<script setup lang="ts">
import { computed } from 'vue'

import { statusTone } from '@/lib/format'
import { useStatusLabel } from '@/lib/labels'

const props = defineProps<{ status: string }>()

const statusLabel = useStatusLabel()
const label = computed(() => statusLabel(props.status))
</script>

<template>
  <span class="badge" :class="statusTone(status)">{{ label }}</span>
</template>

