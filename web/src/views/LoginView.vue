<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'

import Recaptcha from '@/components/Recaptcha.vue'
import { errorMessage } from '@/lib/api'
import { useSessionStore } from '@/stores/session'
import { useToastsStore } from '@/stores/toasts'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const session = useSessionStore()
const toasts = useToastsStore()

const login = ref('')
const password = ref('')
const busy = ref(false)
const failure = ref('')

const captcha = useTemplateRef<{ response: () => string; reset: () => void }>('captcha')

const isAccount = computed(() => session.mode === 'account')
const isOpen = computed(() => session.mode === 'none')
const hasCaptcha = computed(() => session.recaptchaSiteKey !== '')

async function submit() {
  if (busy.value) {
    return
  }
  busy.value = true
  failure.value = ''
  try {
    await session.login(login.value, password.value, captcha.value?.response() ?? '')
    const next = typeof route.query.next === 'string' ? route.query.next : '/'
    toasts.ok(t('login.submit'))
    await router.replace(next.startsWith('/') ? next : '/')
  } catch (error) {
    failure.value = errorMessage(error) || t('login.failed')
    captcha.value?.reset()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="card login-card">
    <header>
      <div>
        <h1>{{ t('login.title') }}</h1>
        <p class="muted small">{{ t('login.subtitle') }}</p>
      </div>
    </header>

    <div v-if="isOpen" class="col">
      <p class="notice">{{ t('login.open') }}</p>
      <RouterLink class="btn primary" to="/">{{ t('nav.dashboard') }}</RouterLink>
    </div>

    <div v-else-if="isAccount" class="col">
      <form class="col" @submit.prevent="submit">
        <label class="field">
          {{ t('login.login') }}
          <input v-model="login" name="login" autocomplete="username" required autofocus />
        </label>
        <label class="field">
          {{ t('login.password') }}
          <input
            v-model="password"
            name="password"
            type="password"
            autocomplete="current-password"
            required
          />
        </label>
        <div v-if="hasCaptcha" class="col">
          <span class="muted small">{{ t('login.captcha') }}</span>
          <Recaptcha ref="captcha" :sitekey="session.recaptchaSiteKey" />
        </div>
        <p v-if="failure" class="notice error">{{ failure }}</p>
        <button class="primary" type="submit" :disabled="busy">
          {{ busy ? t('common.loading') : t('login.submit') }}
        </button>
      </form>
    </div>

    <div v-else class="col">
      <a class="btn primary" href="/api/auth/keycloak/start">{{ t('login.keycloak') }}</a>
    </div>
  </div>
</template>
