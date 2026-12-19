<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute, type RouteLocationRaw } from 'vue-router'
import { Button, Menu, MenuItem } from 'ant-design-vue'
import {
  Blocks,
  BookOpen,
  Building2,
  FileClock,
  ShieldCheck,
  SlidersHorizontal,
  UsersRound,
  X,
} from 'lucide-vue-next'
import type { ClientRoute } from '@stuhelper/client-core'
import { useTheme } from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'

defineProps<{
  items: ClientRoute[]
  target: (path: string) => RouteLocationRaw
  collapsed?: boolean
  mobile?: boolean
}>()
defineEmits<{ close: [] }>()
const route = useRoute()
const { theme } = useTheme()
const { t } = useI18n()
const icons: Record<string, typeof Blocks> = {
  'policies.title': SlidersHorizontal,
  'roles.title': ShieldCheck,
  'bindings.title': UsersRound,
  'audit.title': FileClock,
  'catalog.schools': Building2,
  'catalog.catalog': BookOpen,
}
</script>
<template>
  <div class="brand">
    <img :src="logo" width="28" height="28" alt="" />
    <strong v-if="!collapsed">StuHelper · {{ t('common.admin') }}</strong>
    <Button
      v-if="mobile"
      type="text"
      size="small"
      :aria-label="t('shell.close', { title: t('common.admin') })"
      @click="$emit('close')"
    >
      <X :size="16" />
    </Button>
  </div>
  <nav>
    <Menu mode="inline" :theme="theme" :selected-keys="[route.path]">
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
