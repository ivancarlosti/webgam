import { defineStore } from 'pinia'

export type ToastKind = 'info' | 'ok' | 'error'

export interface Toast {
  id: number
  kind: ToastKind
  message: string
}

let nextID = 1

// useToastsStore shows short-lived messages in the corner of the screen.
export const useToastsStore = defineStore('toasts', {
  state: () => ({
    items: [] as Toast[],
  }),

  actions: {
    push(message: string, kind: ToastKind = 'info') {
      const id = nextID++
      this.items.push({ id, kind, message })
      window.setTimeout(() => this.dismiss(id), kind === 'error' ? 9000 : 4000)
    },

    ok(message: string) {
      this.push(message, 'ok')
    },

    error(message: string) {
      this.push(message, 'error')
    },

    dismiss(id: number) {
      this.items = this.items.filter((toast) => toast.id !== id)
    },
  },
})
