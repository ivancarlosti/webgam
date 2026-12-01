// Small presentation helpers shared by the views.

export function formatDate(value: string | null | undefined, locale: string): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '—'
  }
  return new Intl.DateTimeFormat(locale, {
    dateStyle: 'short',
    timeStyle: 'medium',
  }).format(date)
}

export function formatDuration(milliseconds: number, locale: string): string {
  if (!milliseconds || milliseconds < 0) {
    return '—'
  }
  const number = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 })
  const seconds = milliseconds / 1000
  if (seconds < 60) {
    return `${number.format(seconds)}s`
  }
  const minutes = Math.floor(seconds / 60)
  const rest = Math.round(seconds % 60)
  if (minutes < 60) {
    return `${minutes}m ${rest}s`
  }
  const hours = Math.floor(minutes / 60)
  return `${hours}h ${minutes % 60}m`
}

export function formatBytes(bytes: number): string {
  if (!bytes) {
    return '0 B'
  }
  const units = ['B', 'KiB', 'MiB', 'GiB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit += 1
  }
  return `${value >= 10 || unit === 0 ? Math.round(value) : value.toFixed(1)} ${units[unit]}`
}

// statusTone maps a run status onto the badge classes of style.css.
export function statusTone(status: string): string {
  switch (status) {
    case 'succeeded':
      return 'ok'
    case 'failed':
      return 'fail'
    case 'running':
    case 'queued':
      return 'busy'
    default:
      return ''
  }
}

// shortCommand keeps long commands readable in tables.
export function shortCommand(command: string, limit = 72): string {
  const line = command.trim().replace(/\s+/g, ' ')
  return line.length > limit ? `${line.slice(0, limit - 1)}…` : line
}
