<script setup lang="ts">
// Authenticated shell: navigation, operator menu and page viewport.
import { LogOut, Menu, X } from '@lucide/vue';
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import AppNav from '@/components/AppNav.vue';
import LocaleSwitcher from '@/components/LocaleSwitcher.vue';
import ThemeToggle from '@/components/ThemeToggle.vue';
import { useAuthStore } from '@/stores/auth';
import { useToastStore } from '@/stores/toast';

const { t } = useI18n();
const router = useRouter();
const auth = useAuthStore();
const toast = useToastStore();
const open = ref(false);

const operatorLabel = computed(() => {
  if (auth.open) {
    return t('auth.openMode');
  }
  return auth.operator?.email || auth.operator?.name || '';
});

async function logout(): Promise<void> {
  await auth.logout();
  open.value = false;
  toast.info(t('auth.signedOut'));
  await router.push({ name: 'login' });
}
</script>

<template>
  <div class="min-h-screen lg:flex">
    <aside class="hidden w-64 shrink-0 flex-col border-e border-border bg-card lg:flex">
      <div class="flex h-16 items-center gap-2 border-b border-border px-5">
        <img src="/logo.svg" alt="" class="h-8 w-8" />
        <div>
          <p class="text-sm font-semibold leading-tight">{{ t('app.name') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('app.tagline') }}</p>
        </div>
      </div>
      <div class="flex-1 overflow-y-auto">
        <AppNav />
      </div>
      <div class="border-t border-border p-3 text-xs text-muted-foreground">
        <p class="break-anywhere">{{ operatorLabel }}</p>
        <p class="numeric mt-1">GAM {{ auth.view?.gam_version || '—' }}</p>
      </div>
    </aside>

    <div v-if="open" class="fixed inset-0 z-40 lg:hidden">
      <div class="absolute inset-0 bg-black/50" @click="open = false" />
      <aside class="absolute inset-y-0 start-0 flex w-72 flex-col bg-card shadow-xl">
        <div class="flex h-16 items-center justify-between border-b border-border px-4">
          <span class="text-sm font-semibold">{{ t('app.name') }}</span>
          <button
            type="button"
            class="rounded-md p-2 hover:bg-accent"
            :aria-label="t('common.close')"
            @click="open = false"
          >
            <X class="h-5 w-5" aria-hidden="true" />
          </button>
        </div>
        <div class="flex-1 overflow-y-auto">
          <AppNav compact @navigate="open = false" />
        </div>
      </aside>
    </div>

    <div class="flex min-w-0 flex-1 flex-col">
      <header
        class="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-border bg-background/85 px-4 backdrop-blur"
      >
        <button
          type="button"
          class="rounded-md p-2 hover:bg-accent lg:hidden"
          :aria-label="t('nav.menu')"
          @click="open = true"
        >
          <Menu class="h-5 w-5" aria-hidden="true" />
        </button>
        <div class="min-w-0 flex-1">
          <p class="truncate text-sm text-muted-foreground">{{ t('app.tagline') }}</p>
        </div>
        <LocaleSwitcher />
        <ThemeToggle />
        <div class="hidden items-center gap-2 sm:flex">
          <span class="max-w-[16rem] truncate text-sm text-muted-foreground">
            {{ auth.operator?.email || auth.operator?.name || operatorLabel }}
          </span>
          <button
            v-if="!auth.open"
            type="button"
            class="inline-flex h-9 items-center gap-2 rounded-md border border-border px-3 text-sm hover:bg-accent"
            @click="logout"
          >
            <LogOut class="h-4 w-4" aria-hidden="true" />
            {{ t('nav.logout') }}
          </button>
        </div>
      </header>

      <main class="mx-auto w-full max-w-6xl flex-1 p-4 sm:p-6">
        <RouterView />
      </main>
    </div>
  </div>
</template>
