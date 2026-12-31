<script setup lang="ts">
import { Bell, Check, Globe, LogOut, Monitor, Settings, UserRound } from 'lucide-vue-next'
import { useToast } from '../../shared/ui/toast'
import { useErrorText, useCapabilities, useOidcLogin, useTheme, type ThemeChoice } from '@stuhelper/vue-core'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import SignIn from '../../features/account/SignIn.vue'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from 'reka-ui'
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { useAccess } from '../../features/account/access'
import ProfileAvatar from '../../features/account/ProfileAvatar.vue'
import SessionNotice from '../../shared/ui/SessionNotice.vue'
import { useThemeTransition } from '../transition'
import { useLocaleChange } from './localeChange'

const { t, locale } = useI18n()
const { principal, logout, loading, signInOptions, localAuth, oidc, signInOpen, signInUrl, login, returnTo } =
  useAccess()
const capabilities = useCapabilities()
const { themeChoice } = useTheme()
const changeTheme = useThemeTransition()

// On the narrowest phones the bar has no room for the appearance and language buttons, so the
// account menu offers both; wider screens keep them in the bar and this part is not rendered.
const narrow = ref(false)
let query: MediaQueryList | undefined
const track = () => {
  narrow.value = !!query?.matches
}
onMounted(() => {
  query = typeof window.matchMedia === 'function' ? window.matchMedia('(max-width: 480px)') : undefined
  track()
  query?.addEventListener('change', track)
})
onBeforeUnmount(() => query?.removeEventListener('change', track))
const themes: { value: ThemeChoice; label: string }[] = [
  { value: 'system', label: 'account.menu.themeSystem' },
  { value: 'light', label: 'account.menu.themeLight' },
  { value: 'dark', label: 'account.menu.themeDark' },
]
const menuOpen = ref(false)
async function chooseTheme(value: unknown) {
  if (value !== 'system' && value !== 'light' && value !== 'dark') return
  const box = document.activeElement?.getBoundingClientRect() ?? document.body.getBoundingClientRect()
  menuOpen.value = false
  await nextTick()
  changeTheme(value, box)
}
const { change: chooseLocale, localeOptions } = useLocaleChange()
const oidcStart = useOidcLogin()
const toast = useToast()
const errorText = useErrorText()
watch(oidcStart.error, (error) => { if (error) toast(errorText(error)) })
</script>

<template>
  <SessionNotice />
  <DropdownMenuRoot v-if="principal" v-model:open="menuOpen" :modal="false" :dir="locale === 'ar-EG' ? 'rtl' : 'ltr'">
    <DropdownMenuTrigger class="avatar" data-testid="account" :aria-label="t('nav.account')">
      <ProfileAvatar class="account-icon" :nickname="principal.display_name || principal.username" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="menu account-menu" align="end" :side-offset="8">
        <DropdownMenuItem as-child>
          <RouterLink class="menu-item menu-head" to="/me">
            <span class="menu-name truncate">{{ principal.display_name }}</span>
            <small dir="ltr">@{{ principal.username }}</small>
          </RouterLink>
        </DropdownMenuItem>
        <DropdownMenuSeparator class="menu-sep" />
        <DropdownMenuItem as-child>
          <RouterLink class="menu-item" :to="'/@' + principal.username">
            <UserRound aria-hidden="true" />
            {{ t('profile.public') }}
          </RouterLink>
        </DropdownMenuItem>
        <DropdownMenuItem as-child>
          <RouterLink class="menu-item" :to="'/me/account'">
            <Settings aria-hidden="true" />
            {{ t('account.menu.settings') }}
          </RouterLink>
        </DropdownMenuItem>
        <DropdownMenuItem v-if="!principal.consent_required && capabilities.has('notifications')" as-child>
          <RouterLink class="menu-item" to="/me/notifications">
            <Bell aria-hidden="true" />
            {{ t('notifications.title') }}
          </RouterLink>
        </DropdownMenuItem>
        <template v-if="narrow">
          <DropdownMenuSeparator class="menu-sep" />
          <DropdownMenuSub>
            <DropdownMenuSubTrigger class="menu-item">
              <Monitor aria-hidden="true" />
              {{ t('account.menu.appearance') }}
            </DropdownMenuSubTrigger>
            <DropdownMenuPortal>
              <DropdownMenuSubContent class="menu account-menu" :side-offset="4">
                <DropdownMenuRadioGroup :model-value="themeChoice" @update:model-value="chooseTheme">
                  <DropdownMenuRadioItem
                    v-for="item in themes"
                    :key="item.value"
                    class="menu-item menu-radio"
                    :value="item.value"
                  >
                    {{ t(item.label) }}
                    <Check v-if="themeChoice === item.value" class="menu-check" aria-hidden="true" />
                  </DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
              </DropdownMenuSubContent>
            </DropdownMenuPortal>
          </DropdownMenuSub>
          <DropdownMenuSub>
            <DropdownMenuSubTrigger class="menu-item">
              <Globe aria-hidden="true" />
              {{ t('language.label') }}
            </DropdownMenuSubTrigger>
            <DropdownMenuPortal>
              <DropdownMenuSubContent class="menu account-menu" :side-offset="4">
                <DropdownMenuRadioGroup :model-value="locale" @update:model-value="chooseLocale">
                  <DropdownMenuRadioItem
                    v-for="option in localeOptions"
                    :key="option.value"
                    class="menu-item menu-radio"
                    :value="option.value"
                    :lang="option.value"
                  >
                    {{ option.label }}
                    <Check v-if="locale === option.value" class="menu-check" aria-hidden="true" />
                  </DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
              </DropdownMenuSubContent>
            </DropdownMenuPortal>
          </DropdownMenuSub>
        </template>
        <DropdownMenuSeparator class="menu-sep" />
        <DropdownMenuItem class="menu-item" @select="logout.mutate()">
          <LogOut aria-hidden="true" />
          {{ t('account.menu.signOut') }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
  <a
    v-else-if="!loading && signInUrl"
    class="btn btn-sm btn-primary"
    data-testid="sign-in"
    :href="signInUrl"
    :aria-busy="oidcStart.isPending.value || undefined"
    @click="oidcStart.handleClick($event, returnTo)"
  >
    {{ t('account.signIn') }}
  </a>
  <template v-else-if="!loading && (localAuth || signInOptions.length)">
    <button
      class="btn btn-sm btn-primary"
      type="button"
      data-testid="sign-in"
      @click="signInOpen = true"
    >
      {{ t('account.signIn') }}
    </button>
    <SheetDialog :open="signInOpen" :title="t('account.signIn')" @close="signInOpen = false">
      <SignIn :local-auth="localAuth" :oidc="oidc" :login="login" :return-to="returnTo" />
    </SheetDialog>
  </template>
</template>
<style scoped>
.avatar { --avatar: 32px; padding: 0; border: 0; font: inherit; font-size: .875rem; font-weight: 600; cursor: pointer; transition: transform .3s var(--spring); }
.avatar:active { transform: scale(.92); }
.account-icon { --avatar: 32px; }
</style>
<style>
/* The menu is teleported out of this component, so these rules cannot be scoped. */
@media (max-width: 480px) {
  .account-menu[data-state="closed"] { animation: none; display: none; }
}
.menu-item.menu-head { display: grid; gap: 1px; justify-items: start; }
.menu-head .menu-name { font-weight: 600; }
.menu-head small { color: var(--label-3); font-size: .75rem; }
.menu-head[data-highlighted] small, .menu-head:hover small { color: inherit; }
.menu-item.menu-radio { justify-content: space-between; }
.menu-item .menu-check { color: var(--accent); }
</style>
