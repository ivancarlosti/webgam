<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

import type { TerminalLine } from '@/lib/terminal'

const props = defineProps<{
  lines: TerminalLine[]
  empty?: string
  followLabel?: string
}>()

const pane = ref<HTMLPreElement | null>(null)
const pinned = ref(true)

// The pane follows the newest output only while the reader is already at the
// bottom: a long listing must never pull the view away from the line being read.
function onScroll() {
  const element = pane.value
  if (!element) {
    return
  }
  pinned.value = element.scrollHeight - element.scrollTop - element.clientHeight < 24
}

function stickToBottom() {
  const element = pane.value
  if (!element || !pinned.value) {
    return
  }
  element.scrollTop = element.scrollHeight
}

function follow() {
  const element = pane.value
  if (!element) {
    return
  }
  pinned.value = true
  element.scrollTop = element.scrollHeight
}

watch(
  () => props.lines,
  () => {
    void nextTick(stickToBottom)
  },
)
</script>

<template>
  <div class="terminal-wrap">
    <pre ref="pane" class="terminal" @scroll="onScroll"><template v-if="lines.length"><span
      v-for="(line, index) in lines"
      :key="index"
      :class="line.stream"
    >{{ line.text }}</span></template><template v-else>{{ empty ?? '' }}</template></pre>
    <button
      v-if="lines.length && !pinned && followLabel"
      class="ghost small terminal-follow"
      type="button"
      @click="follow"
    >
      {{ followLabel }}
    </button>
  </div>
</template>
