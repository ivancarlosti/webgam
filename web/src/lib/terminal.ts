// Terminal output is kept as a flat list of chunks: the console appends whatever
// the SSE stream sends, without re-wrapping it.
export type TerminalStream = 'stdout' | 'stderr' | 'meta'

export interface TerminalLine {
  stream: TerminalStream
  text: string
}

// terminalText normalises the line endings a shell may emit.
export function terminalText(data: string): string {
  return data.replace(/\r\n/g, '\n')
}
