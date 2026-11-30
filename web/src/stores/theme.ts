// Theme store.
//
// The preference is `light`, `dark` or `system` and lives in
// `localStorage['webgam.theme']`, the key /theme.js reads before the first paint
// (src/main.ts applies the same value before mount, so the two agree). `system`
// follows `prefers-color-scheme` live.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';

import type { ThemePreference } from '@/types';

/** THEME_KEY is shared with /theme.js. */
export const THEME_KEY = 'webgam.theme';

/** THEMES is the order the switcher cycles through. */
export const THEMES: ThemePreference[] = ['light', 'dark', 'system'];

/** isTheme guards values coming from storage or from the server settings. */
export function isTheme(value: unknown): value is ThemePreference {
  return value === 'light' || value === 'dark' || value === 'system';
}

function readStoredTheme(): ThemePreference | null {
  try {
    const stored = window.localStorage.getItem(THEME_KEY);
    return isTheme(stored) ? stored : null;
  } catch {
    return null;
  }
}

export const useThemeStore = defineStore('theme', () => {
  const preference = ref<ThemePreference>(readStoredTheme() ?? 'system');
  const dark = ref(false);

  const resolved = computed<'light' | 'dark'>(() => (dark.value ? 'dark' : 'light'));

  function prefersDark(): boolean {
    return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false;
  }

  function paint(): void {
    const next = preference.value === 'system' ? prefersDark() : preference.value === 'dark';
    dark.value = next;
    document.documentElement.classList.toggle('dark', next);
    document.documentElement.style.colorScheme = next ? 'dark' : 'light';
  }

  /** set stores and applies a preference; the switcher and Settings call it. */
  function set(next: ThemePreference): void {
    preference.value = isTheme(next) ? next : 'system';
    try {
      window.localStorage.setItem(THEME_KEY, preference.value);
    } catch {
      // Persisting is a nicety; the theme applies either way.
    }
    paint();
  }

  /** cycle walks light -> dark -> system. */
  function cycle(): void {
    const index = THEMES.indexOf(preference.value);
    set(THEMES[(index + 1) % THEMES.length]);
  }

  /** init applies the stored preference, else the administrator default. */
  function init(serverDefault?: string): void {
    const stored = readStoredTheme();
    if (stored) {
      preference.value = stored;
    } else if (isTheme(serverDefault)) {
      preference.value = serverDefault;
    }
    paint();
    const query = window.matchMedia?.('(prefers-color-scheme: dark)');
    if (!query?.addEventListener) {
      return;
    }
    query.addEventListener('change', () => {
      if (preference.value === 'system') {
        paint();
      }
    });
  }

  return { preference, dark, resolved, set, cycle, init };
});
