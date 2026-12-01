// Terminal output is kept as a flat list of chunks: the console appends whatever
// the SSE stream sends, without re-wrapping it.
import { ref, shallowRef, type Ref, type ShallowRef } from 'vue'

export type TerminalStream = 'stdout' | 'stderr' | 'meta'

export interface TerminalLine {
  stream: TerminalStream
  text: string
}

// terminalText normalises the line endings a shell may emit.
export function terminalText(data: string): string {
  return data.replace(/\r\n/g, '\n')
}

// A GAM run can print far more than a browser can paint: `show filelist` on a
// large Drive emits thousands of lines a second. The pane therefore keeps only
// the newest output, and it repaints once per flush instead of once per event.
export const TERMINAL_MAX_CHARS = 160_000
export const TERMINAL_MAX_LINES = 1_200
export const TERMINAL_FLUSH_MS = 120

export interface TerminalOutput {
  // lines is the window the pane renders: the newest output, bounded.
  lines: ShallowRef<TerminalLine[]>
  // trimmed is true once older output was dropped from the window.
  trimmed: Ref<boolean>
  append(stream: TerminalStream, text: string): void
  replace(segments: TerminalLine[]): void
  flush(): void
  reset(): void
  dispose(): void
}

export interface TerminalOutputOptions {
  maxChars?: number
  maxLines?: number
  flushMs?: number
}

// createTerminalOutput builds the accumulator every terminal pane shares. Chunks
// are queued and published in one array assignment, so Vue renders once per
// flush rather than once per SSE frame.
export function createTerminalOutput(options: TerminalOutputOptions = {}): TerminalOutput {
  const maxChars = options.maxChars ?? TERMINAL_MAX_CHARS
  const maxLines = options.maxLines ?? TERMINAL_MAX_LINES
  const flushMs = options.flushMs ?? TERMINAL_FLUSH_MS

  const lines = shallowRef<TerminalLine[]>([])
  const trimmed = ref(false)
  let pending: TerminalLine[] = []
  let timer: ReturnType<typeof setTimeout> | null = null

  function clearTimer() {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  // bounded keeps the tail of the output, whole lines when possible. The head of
  // a single oversized line is cut at the next newline.
  function bounded(all: TerminalLine[]): TerminalLine[] {
    const kept: TerminalLine[] = []
    let total = 0
    for (let index = all.length - 1; index >= 0; index -= 1) {
      const line = all[index]
      if (kept.length >= maxLines) {
        break
      }
      if (kept.length > 0 && total + line.text.length > maxChars) {
        break
      }
      kept.push(line)
      total += line.text.length
    }
    kept.reverse()
    if (kept.length > 0 && total > maxChars) {
      const head = kept[0]
      const tail = head.text.slice(-maxChars)
      const cut = tail.indexOf('\n')
      kept[0] = { stream: head.stream, text: cut === -1 ? tail : tail.slice(cut + 1) }
    }
    if (kept.length < all.length) {
      trimmed.value = true
    }
    return kept
  }

  function flush() {
    clearTimer()
    if (!pending.length) {
      return
    }
    const next = lines.value.concat(pending)
    pending = []
    lines.value = bounded(next)
  }

  function schedule() {
    if (timer === null) {
      timer = setTimeout(flush, flushMs)
    }
  }

  function append(stream: TerminalStream, text: string) {
    const clean = terminalText(text)
    if (!clean) {
      return
    }
    const last = pending[pending.length - 1]
    if (last && last.stream === stream) {
      last.text += clean
    } else {
      pending.push({ stream, text: clean })
    }
    schedule()
  }

  function replace(segments: TerminalLine[]) {
    clearTimer()
    pending = []
    trimmed.value = false
    lines.value = bounded(
      segments
        .map((line) => ({ stream: line.stream, text: terminalText(line.text) }))
        .filter((line) => line.text.length > 0),
    )
  }

  function reset() {
    clearTimer()
    pending = []
    trimmed.value = false
    lines.value = []
  }

  function dispose() {
    clearTimer()
    pending = []
  }

  return { lines, trimmed, append, replace, flush, reset, dispose }
}

