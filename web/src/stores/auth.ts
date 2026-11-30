// Session store: one load per page, shared by the router guard and the shell.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';

import * as api from '@/lib/api';
import type { SessionView } from '@/types';

export const useAuthStore = defineStore('auth', () => {
  const view = ref<SessionView | null>(null);
  const loading = ref(false);
  const loaded = ref(false);
  const error = ref<string | null>(null);

  const authenticated = computed(() => view.value?.authenticated ?? false);
  const operator = computed(() => view.value?.operator);
  const open = computed(() => view.value?.open ?? false);
  const mode = computed(() => view.value?.mode ?? 'account');
  const defaults = computed(() => view.value?.defaults);

  /** load fetches the session once; force re-reads it after a login. */
  async function load(force = false): Promise<SessionView | null> {
    if (loaded.value && !force) {
      return view.value;
    }
    loading.value = true;
    error.value = null;
    try {
      view.value = await api.auth.session();
      loaded.value = true;
      return view.value;
    } catch (failure) {
      error.value = api.messageOf(failure);
      view.value = null;
      loaded.value = true;
      return null;
    } finally {
      loading.value = false;
    }
  }

  /** login authenticates the local account and refreshes the session. */
  async function login(loginName: string, password: string, captcha?: string): Promise<void> {
    await api.auth.login({ login: loginName, password, captcha });
    await load(true);
  }

  /** logout clears the server session and the local copy. */
  async function logout(): Promise<void> {
    try {
      await api.auth.logout();
    } finally {
      if (view.value) {
        view.value = { ...view.value, authenticated: false, operator: undefined };
      }
      loaded.value = false;
    }
  }

  /** invalidate forgets the session after a 401. */
  function invalidate(): void {
    loaded.value = false;
    view.value = null;
  }

  return {
    view, loading, loaded, error,
    authenticated, operator, open, mode, defaults,
    load, login, logout, invalidate,
  };
});
