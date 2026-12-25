<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, type RouteLocationRaw } from 'vue-router'
import { Button, Menu, MenuItem } from 'ant-design-vue'
import {
  Blocks,
  ClipboardList,
  Inbox,
  LayoutDashboard,
  MessagesSquare,
  BookOpen,
  Building2,
  FileClock,
  Scale,
  ShieldCheck,
  SlidersHorizontal,
  UserCheck,
  UserX,
  UsersRound,
  X,
} from 'lucide-vue-next'
import type { ClientRoute } from '@stuhelper/client-core'
import { useTheme } from '@stuhelper/vue-core'
import logo from '../../../../assets/logo/mark.svg'

defineProps<{
  items: ClientRoute[]
  target: (path: string) => RouteLocationRaw
  collapsed?: boolean
  mobile?: boolean
}>()
defineEmits<{ close: [] }>()
const mobileClose = useTemplateRef<{ focus: () => void }>('mobileClose')
defineExpose({ focus: () => mobileClose.value?.focus() })
const route = useRoute()
const { theme } = useTheme()
const { t } = useI18n()
const icons: Record<string, typeof Blocks> = {
  'overview.title': LayoutDashboard,
  'policies.title': SlidersHorizontal,
  'users.title': UsersRound,
  'closures.title': UserX,
  'profileScreening.title': UserCheck,
  'legal.title': Scale,
  'feedback.title': Inbox,
  'roles.title': ShieldCheck,
  'bindings.title': UsersRound,
  'audit.title': FileClock,
  'catalog.schools': Building2,
  'catalog.catalog': BookOpen,
  'page.moderation.queueTitle': ClipboardList,
  'page.moderation.triageTitle': ClipboardList,
  'page.moderation.contentTitle': MessagesSquare,
}
</script>
<template>
  <div class="flex h-14 items-center gap-2.5 px-4 text-foreground">
    <img :src="logo" width="28" height="28" alt="" />
    <strong v-if="!collapsed" class="truncate text-sm font-semibold"
      >StuHelper · {{ t('common.admin') }}</strong
    >
    <Button
      v-if="mobile"
      type="text"
      size="small"
      ref="mobileClose"
      class="ms-auto inline-flex! items-center justify-center"
      :aria-label="t('shell.close', { title: t('common.admin') })"
      @click="$emit('close')"
    >
      <X :size="16" />
    </Button>
  </div>
  <nav class="overflow-y-auto" :class="{ 'p-2': mobile }">
    <Menu
      class="border-e-0! bg-transparent!"
      mode="inline"
      :theme="theme"
      :selected-keys="[route.path]"
    >
      <MenuItem v-for="item in items" :key="item.path" :title="t(item.meta.title)">
        <template #icon
          ><component :is="icons[item.meta.title] ?? Blocks" :size="16" aria-hidden="true"
        /></template>
        <RouterLink :to="target(item.path)" @click="$emit('close')">{{
          t(item.meta.title)
        }}</RouterLink>
      </MenuItem>
    </Menu>
  </nav>
</template>
