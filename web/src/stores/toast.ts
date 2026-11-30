// Toast store: the small transient confirmations of the shell.
import { defineStore } from 'pinia';
import { ref } from 'vue';

export type ToastKind = 'success' | 'error' | 'info';

export interface Toast {
  id: number;
  kind: ToastKind;
  message: string;
}

let nextId = 1;

export const useToastStore = defineStore('toast', () => {
  const items = ref<Toast[]>([]);

  function remove(id: number): void {
    items.value = items.value.filter((item) => item.id !== id);
  }

  function push(kind: ToastKind, message: string): void {
    const id = nextId++;
    items.value = [...items.value, { id, kind, message }];
    window.setTimeout(() => remove(id), kind === 'error' ? 8000 : 4000);
  }

  const success = (message: string): void => push('success', message);
  const error = (message: string): void => push('error', message);
  const info = (message: string): void => push('info', message);

  return { items, push, remove, success, error, info };
});
