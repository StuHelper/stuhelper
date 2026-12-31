<script setup lang="ts">
import { Monitor, Moon, Sun } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTheme, type ThemeChoice } from '@stuhelper/vue-core'
import { useThemeTransition } from '../transition'
import AppTooltip from '../../shared/ui/AppTooltip.vue'

const { theme, systemTheme, themeChoice } = useTheme()

defineOptions({ inheritAttrs: false })

const { t } = useI18n()

const nextChoice = computed<ThemeChoice>(() => {
  const opposite: 'light' | 'dark' = systemTheme.value === 'dark' ? 'light' : 'dark'
  if (themeChoice.value === 'system') return opposite
  if (themeChoice.value === opposite) return systemTheme.value
  return 'system'
})
const nextLabel = computed(() =>
  nextChoice.value === 'system'
    ? t('shell.themeSystem')
    : t(nextChoice.value === 'dark' ? 'shell.themeDark' : 'shell.themeLight'),
)

const changeTheme = useThemeTransition()
function toggle(event: MouseEvent) {
  changeTheme(nextChoice.value, (event.currentTarget as HTMLElement).getBoundingClientRect())
}
</script>

<template>
  <AppTooltip :text="nextLabel">
    <button
      v-bind="$attrs"
      class="btn btn-icon theme"
      type="button"
      :aria-label="nextLabel"
      @click="toggle"
    >
      <Transition name="theme-icon" mode="out-in">
        <Monitor v-if="nextChoice === 'system'" aria-hidden="true" />
        <Sun v-else-if="theme === 'dark'" aria-hidden="true" />
        <Moon v-else aria-hidden="true" />
      </Transition>
    </button>
  </AppTooltip>
</template>
<style scoped>
.theme { background: transparent; color: var(--label-2); }
.theme:hover { background: var(--fill); color: var(--label); }
.theme svg { width: 19px; height: 19px; }
.theme-icon-enter-active { transition: transform .4s var(--spring), opacity .2s; }
.theme-icon-leave-active { transition: transform .15s ease-in, opacity .15s; }
.theme-icon-enter-from { opacity: 0; transform: rotate(-90deg) scale(.5); }
.theme-icon-leave-to { opacity: 0; transform: rotate(90deg) scale(.5); }
</style>
