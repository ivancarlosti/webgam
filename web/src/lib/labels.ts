// Run statuses in lifecycle order, and a translator that never builds a
// dynamic i18n key (the catalogue is typed, so keys stay literal).
import { useI18n } from 'vue-i18n'

export const RUN_STATUSES = ['queued', 'running', 'succeeded', 'failed', 'canceled'] as const

export type RunStatusName = (typeof RUN_STATUSES)[number]

export function useStatusLabel() {
  const { t } = useI18n()
  return (status: string): string => {
    switch (status) {
      case 'queued':
        return t('status.queued')
      case 'running':
        return t('status.running')
      case 'succeeded':
        return t('status.succeeded')
      case 'failed':
        return t('status.failed')
      case 'canceled':
        return t('status.canceled')
      default:
        return status
    }
  }
}
