<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQuery } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Drawer,
  Layout,
  LayoutContent,
  LayoutHeader,
  LayoutSider,
} from 'ant-design-vue'
import { PanelLeftClose, PanelLeftOpen, X, Menu as MenuIcon } from 'lucide-vue-next'
import type { ClientRoute, RouteMeta } from '@stuhelper/client-core'
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import SchoolSwitcher from './SchoolSwitcher.vue'
import AdminMenu from './AdminMenu.vue'
import { filterFields } from './scope'

const props = defineProps<{ menus: ClientRoute[]; current?: RouteMeta; ready: boolean }>()
const { t } = useI18n()
const { principal } = useRuntime()
const route = useRoute()
const router = useRouter()
const school = useSchoolScope()
const collapsed = ref(false)
const drawer = ref(false)
const media = window.matchMedia('(max-width: 767px)')
const mobile = ref(media.matches)
function syncLayout() {
  mobile.value = media.matches
  drawer.value = false
}
media.addEventListener('change', syncLayout)
onBeforeUnmount(() => media.removeEventListener('change', syncLayout))
function toggleSidebar() {
  if (mobile.value) drawer.value = !drawer.value
  else collapsed.value = !collapsed.value
}

const defaultSchool = computed(() => {
  if (school.value || !principal.value || principal.value.is_super_admin) return ''
  const grants = principal.value.grants.filter((g) => g.permission === route.meta.permission)
  return grants.some((g) => g.school === '*') ? '' : (grants[0]?.school ?? '')
})
watch(
  [defaultSchool, () => route.matched.length],
  ([value, matched]) => {
    if (value && matched > 0) school.value = value
  },
  { immediate: true },
)
// Keep only applied filter dimensions for each open tab. The school is shared.
const tabs = ref(new Map<string, LocationQuery>())
const target = (path: string) => ({
  path,
  query: { school: school.value || undefined, ...tabs.value.get(path) },
})
const visited = computed(() =>
  [...tabs.value.keys()].flatMap((path) => props.menus.filter((item) => item.path === path)),
)
watch(
  [
    principal,
    () => props.ready,
    () => props.current,
    () => props.menus,
    () => route.path,
    () => route.matched.length,
  ],
  ([user, ready, current, menus, path, matched]) => {
    if (user && ready && matched > 0 && !current && path === '/' && menus.length > 0) {
      void router.replace(target(menus[0].path))
    }
  },
  { immediate: true },
)
watch(
  [() => route.fullPath, () => props.current, principal],
  ([, current, user]) => {
    drawer.value = false
    if (!user) {
      tabs.value.clear()
      return
    }
    if (!current?.menu) return
    const query: LocationQuery = {}
    for (const key of filterFields) {
      const value = route.query[key]
      if (typeof value === 'string') query[key] = value
    }
    tabs.value.set(route.path, query)
  },
  { immediate: true },
)
function close(path: string) {
  const paths = visited.value.map((item) => item.path)
  const index = paths.indexOf(path)
  if (route.path === path) void router.push(target(paths[index + 1] ?? paths[index - 1]))
  tabs.value.delete(path)
}
</script>
<template>
  <Layout v-if="principal" class="workspace">
    <LayoutSider
      v-if="!mobile"
      class="sidebar"
      collapsible
      :trigger="null"
      :collapsed="collapsed"
      :width="240"
      :collapsed-width="64"
    >
      <AdminMenu :items="menus" :target="target" :collapsed="collapsed" />
    </LayoutSider>
    <Drawer
      v-else
      v-model:open="drawer"
      placement="left"
      :width="260"
      :closable="false"
      :body-style="{ padding: 0 }"
      destroy-on-close
    >
      <div class="sidebar">
        <AdminMenu :items="menus" :target="target" mobile @close="drawer = false" />
      </div>
    </Drawer>
    <Layout class="workspace-main" :inert="drawer">
      <LayoutHeader class="top">
        <Button
          type="text"
          size="small"
          :aria-label="t('shell.sidebar')"
          :aria-expanded="mobile ? drawer : !collapsed"
          @click="toggleSidebar"
        >
          <MenuIcon v-if="mobile" :size="16" />
          <PanelLeftOpen v-else-if="collapsed" :size="16" />
          <PanelLeftClose v-else :size="16" />
        </Button>
        <SchoolSwitcher />
        <div class="tools"><slot name="tools" /></div>
      </LayoutHeader>
      <div v-if="visited.length" class="tabs" data-testid="tabs">
        <div v-for="item of visited" :key="item.path" :class="{ active: route.path === item.path }">
          <RouterLink :to="target(item.path)">{{ t(item.meta.title) }}</RouterLink>
          <button
            v-if="visited.length > 1"
            :aria-label="t('shell.close', { title: t(item.meta.title) })"
            @click="close(item.path)"
          >
            <X :size="14" />
          </button>
        </div>
      </div>
      <LayoutContent class="page">
        <h1 v-if="current">{{ t(current.title) }}</h1>
        <Alert v-if="ready && !current" type="error" show-icon :message="t('error.forbidden')" />
        <RouterView v-else-if="current && !defaultSchool" />
      </LayoutContent>
    </Layout>
  </Layout>
  <main v-else class="login-page">
    <div class="tools"><slot name="tools" /></div>
    <slot />
  </main>
</template>
