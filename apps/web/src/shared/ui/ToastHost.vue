<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Toaster } from 'vue-sonner'
import 'vue-sonner/style.css'

const { t, locale } = useI18n()
const dir = computed<'rtl' | 'ltr'>(() => (locale.value === 'ar-EG' ? 'rtl' : 'ltr'))
</script>

<template>
  <Toaster
    :dir="dir"
    position="bottom-center"
    :visible-toasts="3"
    :container-aria-label="t('common.notificationsRegion')"
    :close-button-aria-label="t('common.close')"
    :toast-options="{ class: 'app-sonner-toast' }"
  />
</template>

<style>
[data-sonner-toaster] { font-family: inherit; }
[data-sonner-toaster] [data-sonner-toast].app-sonner-toast {
  --normal-bg: var(--glass-strong);
  --normal-text: var(--label);
  --normal-border: var(--separator);
  --border-radius: var(--radius);
  border-radius: var(--radius);
  box-shadow: var(--glass-edge), var(--glass-shadow);
  backdrop-filter: var(--glass-filter);
  font-size: .9375rem;
  line-height: 1.4;
  overflow-wrap: anywhere;
}
[data-sonner-toaster] .app-sonner-toast [data-button] {
  background: var(--accent-fill);
  color: var(--on-accent);
  border-radius: var(--pill);
}
</style>
