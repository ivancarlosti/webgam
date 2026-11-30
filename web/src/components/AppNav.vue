<script setup lang="ts">
// Navigation lists shared by the desktop sidebar and the mobile drawer.
import {
  Clock,
  FileText,
  FolderKanban,
  Info,
  Key,
  LayoutDashboard,
  List,
  Package,
  Settings,
  Terminal,
} from '@lucide/vue';
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

defineProps<{ compact?: boolean }>();
const emit = defineEmits<{ (event: 'navigate'): void }>();
const { t } = useI18n();

const mainNav = computed(() => [
  { name: 'dashboard', label: t('nav.dashboard'), icon: LayoutDashboard },
  { name: 'projects', label: t('nav.projects'), icon: FolderKanban },
  { name: 'console', label: t('nav.console'), icon: Terminal },
  { name: 'runs', label: t('nav.runs'), icon: List },
  { name: 'jobs', label: t('nav.jobs'), icon: Clock },
  { name: 'gam', label: t('nav.gam'), icon: Package },
]);

const systemNav = computed(() => [
  { name: 'settings', label: t('nav.settings'), icon: Settings },
  { name: 'tokens', label: t('nav.tokens'), icon: Key },
  { name: 'audit', label: t('nav.audit'), icon: FileText },
  { name: 'about', label: t('nav.about'), icon: Info },
]);

const groups = computed(() => [
  { label: '', items: mainNav.value },
  { label: t('nav.system'), items: systemNav.value },
]);
</script>

<template>
  <nav class="space-y-6" :class="compact ? 'p-3' : 'p-3'">
    <div v-for="group in groups" :key="group.label" class="space-y-1">
      <p v-if="group.label" class="px-3 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {{ group.label }}
      </p>
      <RouterLink
        v-for="item in group.items"
        :key="item.name"
        :to="{ name: item.name }"
        class="flex items-center gap-3 rounded-md px-3 py-2 text-sm font-medium text-muted-foreground transition hover:bg-accent hover:text-foreground"
        active-class="bg-primary/10 text-primary"
        @click="emit('navigate')"
      >
        <component :is="item.icon" class="h-4 w-4" aria-hidden="true" />
        {{ item.label }}
      </RouterLink>
    </div>
  </nav>
</template>
