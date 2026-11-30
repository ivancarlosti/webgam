<script setup lang="ts">
// Login screen: local account (with optional reCAPTCHA) or OIDC.
import { KeyRound, ShieldCheck } from '@lucide/vue';
import { computed, nextTick, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';

import { useAuthStore } from '@/stores/auth';

interface Grecaptcha {
  getResponse: () => string;
  reset: () => void;
  render: (element: HTMLElement, options: Record<string, unknown>) => number;
}

declare global {
  interface Window {
    grecaptcha?: Grecaptcha;
  }
}

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const auth = useAuthStore();

const login = ref('');
const password = ref('');
const busy = ref(false);
const error = ref('');
const captchaSlot = ref<HTMLElement | null>(null);
const captchaReady = ref(false);

const captcha = computed(() => auth.view?.captcha);
const openMode = computed(() => auth.open);

onMounted(async () => {
  if (!auth.loaded) {
    await auth.load();
  }
  const failure = route.query.error;
  if (failure === 'state') {
    error.value = t('auth.errorState');
  } else if (failure === 'oidc') {
    error.value = t('auth.errorOidc');
  }
  if (captcha.value?.enabled) {
    await loadRecaptcha();
  }
});

/**
 * loadRecaptcha injects Google's script once and renders the checkbox. The
 * origin is allowed by the CSP of the Go server.
 */
async function loadRecaptcha(): Promise<void> {
  const siteKey = captcha.value?.site_key;
  if (!siteKey) {
    return;
  }
  await new Promise<void>((resolve) => {
    if (window.grecaptcha?.render) {
      resolve();
      return;
    }
    const script = document.createElement('script');
    script.src = 'https://www.google.com/recaptcha/api.js?render=explicit';
    script.async = true;
    script.defer = true;
    script.onload = () => resolve();
    script.onerror = () => resolve();
    document.head.appendChild(script);
  });
  await nextTick();
  if (window.grecaptcha?.render && captchaSlot.value) {
    window.grecaptcha.render(captchaSlot.value, { sitekey: siteKey });
    captchaReady.value = true;
  }
}

async function submit(): Promise<void> {
  busy.value = true;
  error.value = '';
  try {
    const token = captcha.value?.enabled && window.grecaptcha ? window.grecaptcha.getResponse() : '';
    await auth.login(login.value, password.value, token);
    const target = typeof route.query.redirect_to === 'string' ? route.query.redirect_to : '/';
    await router.replace(target);
  } catch {
    error.value = t('auth.errorInvalid');
    window.grecaptcha?.reset();
  } finally {
    busy.value = false;
  }
}

function continueOpen(): void {
  void router.replace({ name: 'dashboard' });
}
</script>

<template>
  <div class="flex min-h-screen items-center justify-center bg-background p-4">
    <div class="w-full max-w-md rounded-xl border border-border bg-card p-6 shadow-sm">
      <div class="mb-6 flex items-center gap-3">
        <img src="/logo.svg" alt="" class="h-10 w-10" />
        <div>
          <h1 class="text-xl font-semibold">{{ t('app.name') }}</h1>
          <p class="text-sm text-muted-foreground">{{ t('auth.subtitle') }}</p>
        </div>
      </div>

      <div
        v-if="error"
        class="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
      >
        {{ error }}
      </div>

      <template v-if="openMode">
        <p class="mb-4 text-sm text-muted-foreground">{{ t('auth.openModeHint') }}</p>
        <button
          type="button"
          class="inline-flex w-full items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
          @click="continueOpen"
        >
          <ShieldCheck class="h-4 w-4" aria-hidden="true" />
          {{ t('auth.continue') }}
        </button>
      </template>

      <template v-else-if="auth.mode === 'account'">
        <form class="space-y-4" @submit.prevent="submit">
          <div>
            <label for="login" class="mb-1 block text-sm font-medium">{{ t('auth.login') }}</label>
            <input
              id="login"
              v-model="login"
              type="email"
              autocomplete="username"
              required
              class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label for="password" class="mb-1 block text-sm font-medium">{{ t('auth.password') }}</label>
            <input
              id="password"
              v-model="password"
              type="password"
              autocomplete="current-password"
              required
              class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
            />
          </div>
          <div v-if="captcha?.enabled" class="space-y-2">
            <p class="text-sm font-medium">{{ t('auth.captcha') }}</p>
            <div ref="captchaSlot" />
            <p v-if="!captchaReady" class="text-xs text-muted-foreground">{{ t('auth.captchaLoading') }}</p>
          </div>
          <button
            type="submit"
            :disabled="busy"
            class="inline-flex w-full items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60"
          >
            <KeyRound class="h-4 w-4" aria-hidden="true" />
            {{ busy ? t('auth.signingIn') : t('auth.signIn') }}
          </button>
        </form>
      </template>

      <template v-else>
        <p class="mb-4 text-sm text-muted-foreground">{{ t('auth.keycloakHint') }}</p>
        <a
          :href="'/api/auth/keycloak'"
          class="inline-flex w-full items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
        >
          <KeyRound class="h-4 w-4" aria-hidden="true" />
          {{ t('auth.keycloak') }}
        </a>
      </template>

      <p class="mt-6 text-center text-xs text-muted-foreground">{{ t('app.description') }}</p>
    </div>
  </div>
</template>
