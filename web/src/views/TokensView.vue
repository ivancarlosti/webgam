<script setup lang="ts">
// API tokens: the programmatic credentials of the API.
import { Copy, Plus } from '@lucide/vue';
import { onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import PageHeader from '@/components/PageHeader.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import * as api from '@/lib/api';
import { formatDateTime, formatRelative } from '@/lib/format';
import { useToastStore } from '@/stores/toast';
import type { APIToken, IssuedToken } from '@/types';

const { t, locale } = useI18n();
const toast = useToastStore();

const tokens = ref<APIToken[]>([]);
const loading = ref(true);
const error = ref('');
const name = ref('');
const creating = ref(false);
const issuing = ref<IssuedToken | null>(null);
const copied = ref(false);

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    tokens.value = (await api.tokens.list()).tokens;
  } catch (failure) {
    error.value = api.messageOf(failure);
  } finally {
    loading.value = false;
  }
}

async function create(): Promise<void> {
  if (name.value.trim() === '') {
    return;
  }
  creating.value = true;
  try {
    issuing.value = await api.tokens.create(name.value.trim());
    name.value = '';
    copied.value = false;
    await load();
  } catch (failure) {
    toast.error(api.messageOf(failure));
  } finally {
    creating.value = false;
  }
}

async function revoke(token: APIToken): Promise<void> {
  if (!window.confirm(t('tokens.revokeConfirm', { name: token.name }))) {
    return;
  }
  try {
    await api.tokens.revoke(token.id);
    toast.success(t('tokens.revoked'));
    await load();
  } catch (failure) {
    toast.error(api.messageOf(failure));
  }
}

async function copy(): Promise<void> {
  if (!issuing.value) {
    return;
  }
  try {
    await navigator.clipboard.writeText(issuing.value.token);
    copied.value = true;
    toast.success(t('common.copied'));
  } catch {
    toast.error(t('common.copyFailed'));
  }
}

onMounted(load);
</script>

<template>
  <div>
    <PageHeader :title="t('tokens.title')" :subtitle="t('tokens.subtitle')" />

    <section class="mb-6 rounded-lg border border-border bg-card p-4">
      <h2 class="mb-3 text-sm font-semibold">{{ t('tokens.newToken') }}</h2>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="create">
        <div class="min-w-[16rem] flex-1">
          <label for="token-name" class="mb-1 block text-sm font-medium">{{ t('tokens.name') }}</label>
          <input id="token-name" v-model="name" required maxlength="190" class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm" :placeholder="t('tokens.nameHint')" />
        </div>
        <button type="submit" :disabled="creating" class="inline-flex items-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60">
          <Plus class="h-4 w-4" aria-hidden="true" />
          {{ creating ? t('common.saving') : t('tokens.create') }}
        </button>
      </form>

      <div v-if="issuing" class="mt-4 rounded-md border border-warning/40 bg-warning/10 p-3">
        <p class="text-sm font-medium">{{ t('tokens.tokenOnce') }}</p>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('tokens.tokenWarning') }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <code class="numeric break-anywhere rounded bg-background px-2 py-1 font-mono text-xs">{{ issuing.token }}</code>
          <button type="button" class="inline-flex items-center gap-1 rounded-md border border-border px-2 py-1 text-xs hover:bg-accent" @click="copy">
            <Copy class="h-3 w-3" aria-hidden="true" />
            {{ copied ? t('common.copied') : t('common.copy') }}
          </button>
        </div>
      </div>
    </section>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    <p v-else-if="error" class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {{ error }}
    </p>
    <div v-else-if="tokens.length === 0" class="rounded-lg border border-dashed border-border p-6 text-center">
      <p class="font-medium">{{ t('tokens.empty') }}</p>
      <p class="mt-1 text-sm text-muted-foreground">{{ t('tokens.emptyHint') }}</p>
    </div>

    <div v-else class="overflow-x-auto rounded-lg border border-border">
      <table class="w-full min-w-[40rem] text-sm">
        <thead class="bg-muted/60 text-xs uppercase tracking-wide text-muted-foreground">
          <tr>
            <th class="px-4 py-3 text-start">{{ t('tokens.name') }}</th>
            <th class="px-4 py-3 text-start">{{ t('tokens.prefix') }}</th>
            <th class="px-4 py-3 text-start">{{ t('common.status') }}</th>
            <th class="px-4 py-3 text-start">{{ t('tokens.created') }}</th>
            <th class="px-4 py-3 text-start">{{ t('tokens.lastUsed') }}</th>
            <th class="px-4 py-3 text-end">{{ t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="token in tokens" :key="token.id" class="border-t border-border">
            <td class="px-4 py-3 font-medium">{{ token.name }}</td>
            <td class="numeric px-4 py-3 font-mono text-xs">{{ token.prefix }}…</td>
            <td class="px-4 py-3">
              <StatusBadge :tone="token.revoked_at ? 'danger' : 'success'">
                {{ token.revoked_at ? t('tokens.statusRevoked') : t('tokens.statusActive') }}
              </StatusBadge>
            </td>
            <td class="px-4 py-3 text-muted-foreground">{{ formatDateTime(token.created_at, locale) }}</td>
            <td class="px-4 py-3 text-muted-foreground">
              {{ token.last_used_at ? formatRelative(token.last_used_at, locale) : t('common.never') }}
            </td>
            <td class="px-4 py-3 text-end">
              <button
                v-if="!token.revoked_at"
                type="button"
                class="rounded-md border border-destructive/50 px-2 py-1 text-xs text-destructive hover:bg-destructive/10"
                @click="revoke(token)"
              >
                {{ t('tokens.revoke') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
