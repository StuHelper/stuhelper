<script setup lang="ts">
import { computed, ref, useTemplateRef, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RouteLocationRaw } from 'vue-router'
import { Button, Menu, MenuItem, SubMenu } from 'ant-design-vue'
import {
  Activity,
  BookMarked,
  FolderOpen,
  GraduationCap,
  ListChecks,
  MessagesSquare,
  Puzzle,
  Settings,
  Shield,
  X,
} from 'lucide-vue-next'
import type { ClientRoute } from '@stuhelper/client-core'
import { useTheme } from '@stuhelper/vue-core'
import { useActiveScroll } from './useActiveScroll'
import logo from '../../../../assets/logo/mark.svg'

const props = defineProps<{
  items: ClientRoute[]
  activePath: string
  target: (path: string) => RouteLocationRaw
  collapsed?: boolean
  mobile?: boolean
}>()
defineEmits<{ close: [] }>()
const mobileClose = useTemplateRef<{ focus: () => void }>('mobileClose')
defineExpose({ focus: () => mobileClose.value?.focus() })
const { theme } = useTheme()
const { t, te } = useI18n()
const groupIcons: Record<string, Component> = {
  moderation: ListChecks,
  academic: GraduationCap,
  resources: FolderOpen,
  community: MessagesSquare,
  access: Shield,
  platform: Settings,
  operations: Activity,
  extensions: Puzzle,
}
function groupTitle(group: string) {
  if (group === 'moderation') return t('capability.moderation')
  const key = 'shell.groups.' + group
  return te(key) ? t(key) : group
}
function iconOf(item: ClientRoute) {
  const icon = item.meta.icon
  return typeof icon === 'function' || (icon && typeof icon === 'object') ? icon : BookMarked
}
const groups = computed(() => {
  const byGroup = new Map<string, ClientRoute[]>()
  for (const item of props.items) {
    const group = typeof item.meta.group === 'string' ? item.meta.group : 'extensions'
    if (!byGroup.has(group)) byGroup.set(group, [])
    byGroup.get(group)!.push(item)
  }
  return Array.from(byGroup, ([key, items]) => ({ key, items }))
})
const expanded = ref<string[]>([])
const openKeys = ref<string[]>([])
watch(
  [groups, () => props.activePath, () => props.collapsed],
  () => {
    const group = groups.value.find(({ items }) => items.some((item) => item.path === props.activePath))
    if (group && group.key !== 'overview' && !expanded.value.includes(group.key)) {
      expanded.value.push(group.key)
    }
    openKeys.value = props.collapsed ? [] : [...expanded.value]
  },
  { immediate: true },
)
function toggleGroups(keys: (string | number)[]) {
  openKeys.value = keys.map(String)
  if (!props.collapsed) expanded.value = openKeys.value
}
const navigation = useTemplateRef('navigation')
useActiveScroll(
  navigation,
  '.ant-menu-item-selected, .ant-menu-inline-collapsed .ant-menu-submenu-selected',
  'vertical',
)
</script>
<template>
  <div class="flex min-h-14 shrink-0 items-center gap-2.5 px-4 text-foreground">
    <img :src="logo" width="28" height="28" alt="" />
    <strong v-if="!collapsed" class="min-w-0 text-sm leading-tight font-semibold"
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
  <nav ref="navigation" class="admin-navigation min-h-0 flex-1 overflow-y-auto" :class="{ 'p-2': mobile }">
    <Menu
      class="w-full! border-e-0! bg-transparent!"
      mode="inline"
      :inline-indent="16"
      :theme="theme"
      :open-keys="openKeys"
      :selected-keys="[activePath]"
      @open-change="toggleGroups"
    >
      <template v-for="group in groups" :key="group.key">
        <template v-if="group.key === 'overview'">
          <MenuItem v-for="item in group.items" :key="item.path" :title="t(item.meta.title)">
            <template #icon><component :is="iconOf(item)" :size="16" aria-hidden="true" /></template>
            <RouterLink :to="target(item.path)" @click="$emit('close')">{{ t(item.meta.title) }}</RouterLink>
          </MenuItem>
        </template>
        <SubMenu v-else :key="group.key" :title="groupTitle(group.key)">
          <template #icon>
            <component :is="groupIcons[group.key] ?? Puzzle" :size="16" aria-hidden="true" />
          </template>
          <MenuItem v-for="item in group.items" :key="item.path" :title="t(item.meta.title)">
            <template #icon><component :is="iconOf(item)" :size="16" aria-hidden="true" /></template>
            <RouterLink :to="target(item.path)" @click="$emit('close')">{{ t(item.meta.title) }}</RouterLink>
          </MenuItem>
        </SubMenu>
      </template>
    </Menu>
  </nav>
</template>

<style scoped>
.admin-navigation :deep(.ant-menu-inline .ant-menu-item),
.admin-navigation :deep(.ant-menu-inline .ant-menu-submenu-title) {
  height: auto;
  min-height: 40px;
  padding-block: 8px;
  line-height: 1.4;
}
.admin-navigation :deep(.ant-menu-inline .ant-menu-title-content) {
  white-space: normal;
  overflow-wrap: anywhere;
  text-overflow: clip;
}
.admin-navigation :deep(.ant-menu-item-icon) {
  flex-shrink: 0;
}

@media (prefers-reduced-motion: reduce) {
  /* Ant's inline menu sets an !important transition that wins over the
     global reduced-motion rule and moves subsequent titles mid-click. */
  .admin-navigation :deep(.ant-menu .ant-motion-collapse) {
    transition: none !important;
  }
}
</style>
