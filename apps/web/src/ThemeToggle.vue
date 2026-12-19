<script setup lang="ts">
import { nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { Moon, Sun } from 'lucide-vue-next'
import { useTheme } from '@stuhelper/vue-core'

const { t } = useI18n()
const { theme, toggle } = useTheme()
let active: ViewTransition | undefined
function reveal(event: MouseEvent) {
  if (!document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    toggle()
    return
  }
  const root = document.documentElement
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
  root.style.setProperty('--theme-x', box.left + box.width / 2 + 'px')
  root.style.setProperty('--theme-y', box.top + box.height / 2 + 'px')
  root.classList.add('theme-switching')
  const transition = document.startViewTransition(async () => {
    toggle()
    await nextTick()
  })
  active = transition
  // A second click can skip the previous animation while its update still runs.
  void transition.ready.catch(() => undefined)
  void transition.finished
    .catch(() => undefined)
    .finally(() => {
      if (active !== transition) return
      active = undefined
      root.classList.remove('theme-switching')
      root.style.removeProperty('--theme-x')
      root.style.removeProperty('--theme-y')
    })
}
</script>
<template>
  <button
    class="btn btn-ghost btn-icon theme"
    data-testid="theme"
    type="button"
    :aria-label="t('common.theme')"
    :aria-pressed="theme === 'dark'"
    @click="reveal"
  >
    <Transition name="theme-icon" mode="out-in">
      <Sun v-if="theme === 'dark'" aria-hidden="true" />
      <Moon v-else aria-hidden="true" />
    </Transition>
  </button>
</template>
