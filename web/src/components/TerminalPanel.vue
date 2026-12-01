<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

import type { TerminalLine } from '@/lib/terminal'

const props = defineProps<{
  lines: TerminalLine[]
  empty?: string
}>()

const pane = ref<HTMLPreElement | null>(null)

// Keep the newest output in view, the way a terminal does.
function stickToBottom() {
  const element = pane.value
  if (!element) {
    return
  }
  element.scrollTop = element.scrollHeight
}

watch(
  () => props.lines.length,
  () => {
    void nextTick(stickToBottom)
  },
)
</script>

<template>
  <pre ref="pane" class="terminal"><template v-if="lines.length"><span
    v-for="(line, index) in lines"
    :key="index"
    :class="line.stream"
  >{{ line.text }}</span></template><template v-else>{{ empty ?? '' }}</template></pre>
</template>
