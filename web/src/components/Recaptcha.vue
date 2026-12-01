<script setup lang="ts">
import { onMounted, ref } from 'vue'

// The widget is only rendered when the instance has reCAPTCHA enabled, so the
// script is loaded lazily and errors are swallowed: the login call will report
// the missing captcha in that case.
interface Grecaptcha {
  render(target: HTMLElement, options: Record<string, unknown>): number
  getResponse(id?: number): string
  reset(id?: number): void
}

function widgetAPI(): Grecaptcha | undefined {
  return (window as unknown as { grecaptcha?: Grecaptcha }).grecaptcha
}

const props = defineProps<{ sitekey: string }>()

const host = ref<HTMLDivElement | null>(null)
let widget: number | null = null

function loadScript(): Promise<Grecaptcha> {
  return new Promise((resolve, reject) => {
    const ready = widgetAPI()
    if (ready) {
      resolve(ready)
      return
    }
    const script = document.createElement('script')
    script.src = 'https://www.google.com/recaptcha/api.js?render=explicit'
    script.async = true
    script.defer = true
    script.onload = () => {
      const api = widgetAPI()
      if (api) {
        resolve(api)
      } else {
        reject(new Error('reCAPTCHA did not initialise'))
      }
    }
    script.onerror = () => reject(new Error('cannot load reCAPTCHA'))
    document.head.appendChild(script)
  })
}

onMounted(async () => {
  try {
    const api = await loadScript()
    if (!host.value) {
      return
    }
    widget = api.render(host.value, {
      sitekey: props.sitekey,
      theme: document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light',
    })
  } catch {
    widget = null
  }
})

function response(): string {
  if (widget === null) {
    return ''
  }
  return widgetAPI()?.getResponse(widget) ?? ''
}

function reset() {
  if (widget !== null) {
    widgetAPI()?.reset(widget)
  }
}

defineExpose({ response, reset })
</script>

<template>
  <div ref="host" class="recaptcha"></div>
</template>
