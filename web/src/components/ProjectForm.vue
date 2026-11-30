<script setup lang="ts">
// Project editor form, shared by the list (create) and the detail screen (edit).
import { reactive, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import type { ProjectInput, ProjectView } from '@/types';

const props = defineProps<{
  project?: ProjectView | null;
  busy?: boolean;
  submitLabel: string;
}>();

const emit = defineEmits<{ (event: 'submit', payload: ProjectInput): void; (event: 'cancel'): void }>();
const { t } = useI18n();

const form = reactive({
  slug: '',
  name: '',
  domain: '',
  customer_id: '',
  admin_email: '',
  auth_mode: 'oauth2' as 'oauth2' | 'service_account',
  enabled: true,
});

watch(
  () => props.project,
  (project) => {
    form.slug = project?.slug ?? '';
    form.name = project?.name ?? '';
    form.domain = project?.domain ?? '';
    form.customer_id = project?.customer_id ?? '';
    form.admin_email = project?.admin_email ?? '';
    form.auth_mode = project?.auth_mode === 'service_account' ? 'service_account' : 'oauth2';
    form.enabled = project?.enabled ?? true;
  },
  { immediate: true },
);

function submit(): void {
  emit('submit', {
    slug: form.slug,
    name: form.name,
    domain: form.domain,
    customer_id: form.customer_id,
    admin_email: form.admin_email,
    auth_mode: form.auth_mode,
    enabled: form.enabled,
  });
}
</script>

<template>
  <form class="grid gap-4 sm:grid-cols-2" @submit.prevent="submit">
    <div>
      <label for="project-slug" class="mb-1 block text-sm font-medium">{{ t('projects.slug') }}</label>
      <input
        id="project-slug"
        v-model="form.slug"
        :disabled="Boolean(project)"
        required
        pattern="[A-Za-z][A-Za-z0-9_-]{0,31}"
        class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm disabled:opacity-60"
      />
      <p class="mt-1 text-xs text-muted-foreground">{{ t('projects.slugHint') }}</p>
    </div>
    <div>
      <label for="project-name" class="mb-1 block text-sm font-medium">{{ t('projects.name') }}</label>
      <input
        id="project-name"
        v-model="form.name"
        required
        maxlength="190"
        class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
    </div>
    <div>
      <label for="project-domain" class="mb-1 block text-sm font-medium">{{ t('projects.domain') }}</label>
      <input
        id="project-domain"
        v-model="form.domain"
        placeholder="example.com"
        class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
      <p class="mt-1 text-xs text-muted-foreground">{{ t('projects.domainHint') }}</p>
    </div>
    <div>
      <label for="project-customer" class="mb-1 block text-sm font-medium">{{ t('projects.customerId') }}</label>
      <input
        id="project-customer"
        v-model="form.customer_id"
        placeholder="my_customer"
        class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
      <p class="mt-1 text-xs text-muted-foreground">{{ t('projects.customerIdHint') }}</p>
    </div>
    <div>
      <label for="project-admin" class="mb-1 block text-sm font-medium">{{ t('projects.adminEmail') }}</label>
      <input
        id="project-admin"
        v-model="form.admin_email"
        type="email"
        class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
      <p class="mt-1 text-xs text-muted-foreground">{{ t('projects.adminEmailHint') }}</p>
    </div>
    <div>
      <label for="project-auth" class="mb-1 block text-sm font-medium">{{ t('projects.authMode') }}</label>
      <select
        id="project-auth"
        v-model="form.auth_mode"
        class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
      >
        <option value="oauth2">{{ t('projects.authModeOauth2') }}</option>
        <option value="service_account">{{ t('projects.authModeServiceAccount') }}</option>
      </select>
      <p class="mt-1 text-xs text-muted-foreground">{{ t('projects.authModeHint') }}</p>
    </div>
    <label class="flex items-center gap-2 text-sm">
      <input v-model="form.enabled" type="checkbox" class="h-4 w-4 rounded border-input" />
      {{ t('projects.enabled') }}
    </label>
    <div class="flex items-center justify-end gap-2 sm:col-span-2">
      <button type="button" class="rounded-md border border-border px-3 py-2 text-sm hover:bg-accent" @click="emit('cancel')">
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        :disabled="busy"
        class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-60"
      >
        {{ busy ? t('common.saving') : submitLabel }}
      </button>
    </div>
  </form>
</template>
