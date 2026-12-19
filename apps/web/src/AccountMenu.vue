<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Eye, LogOut, UserRound } from 'lucide-vue-next'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from 'reka-ui'
import { direction } from '@stuhelper/i18n'
import type { components } from '@stuhelper/client-core'
import ProfileAvatar from './ProfileAvatar.vue'

defineProps<{ principal: components['schemas']['Principal'] }>()
defineEmits<{ logout: [] }>()
const { t, locale } = useI18n()
</script>
<template>
  <DropdownMenuRoot :modal="false" :dir="direction(locale)">
    <DropdownMenuTrigger class="account" data-testid="account" :aria-label="principal.display_name">
      <ProfileAvatar :name="principal.display_name" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="menu" align="end" :side-offset="8" :collision-padding="8">
        <div class="menu-head">
          <strong
            ><bdi>{{ principal.display_name }}</bdi></strong
          >
          <small
            ><bdi dir="ltr">@{{ principal.username }}</bdi></small
          >
        </div>
        <DropdownMenuSeparator class="menu-sep" />
        <DropdownMenuItem as-child>
          <RouterLink class="menu-item" to="/profile">
            <UserRound aria-hidden="true" />{{ t('profile.title') }}
          </RouterLink>
        </DropdownMenuItem>
        <DropdownMenuItem as-child>
          <RouterLink class="menu-item" :to="'/@' + principal.username">
            <Eye aria-hidden="true" />{{ t('profile.public') }}
          </RouterLink>
        </DropdownMenuItem>
        <DropdownMenuSeparator class="menu-sep" />
        <DropdownMenuItem class="menu-item" @select="$emit('logout')">
          <LogOut aria-hidden="true" />{{ t('auth.logout') }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
