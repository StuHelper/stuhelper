<script setup lang="ts">
import { computed, onBeforeUnmount, useTemplateRef, ref, watch, watchEffect } from 'vue'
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
import { PanelLeftClose, PanelLeftOpen, Search, X, Menu as MenuIcon } from 'lucide-vue-next'
import type { ClientRoute, RouteMeta } from '@stuhelper/client-core'
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import SchoolSwitcher from './SchoolSwitcher.vue'
import CommandPalette from './CommandPalette.vue'
import AdminMenu from './AdminMenu.vue'
import { useActiveScroll } from './useActiveScroll'
import { filterFields } from '../shared/scope'

const props = defineProps<{ menus: ClientRoute[]; current?: RouteMeta; ready: boolean }>()
const { t } = useI18n()
const { principal } = useRuntime()
const route = useRoute()
const router = useRouter()
const school = useSchoolScope()
const commandPaletteOpen = ref(false)
const commandHotkeyLabel = /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent)
  ? '⌘K'
  : 'Ctrl K'
const sidebarToggle = useTemplateRef<{ focus: () => void }>('sidebarToggle')
const mobileMenu = useTemplateRef<InstanceType<typeof AdminMenu>>('mobileMenu')
function focusMenuButton(open: boolean) {
  if (open) mobileMenu.value?.focus()
  else sidebarToggle.value?.focus()
}
const collapsed = ref(false)
const drawer = ref(false)
const media = window.matchMedia('(max-width: 959px)')
const mobile = ref(media.matches)
const compact = computed(() => mobile.value && route.path === '/moderation/triage' && props.current)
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
  if (grants.some((g) => g.school === '*')) return ''
  if (route.meta.allSchools) {
    const schools = new Set(grants.map((g) => g.school).filter((s) => s && s !== '*'))
    return schools.size === 1 ? [...schools][0] : ''
  }
  return grants[0]?.school ?? ''
})
watchEffect(() => {
  if (defaultSchool.value && route.matched.length > 0) school.value = defaultSchool.value
})
// Keep only applied filter dimensions for each open tab. The school is shared.
const tabs = ref(new Map<string, LocationQuery>())
watch(school, () => {
  for (const [path, query] of tabs.value) {
    if (query.campus || query.group_id) {
      tabs.value.set(path, query.module ? { module: query.module } : {})
    }
  }
})
const tabStrip = useTemplateRef('tabStrip')
useActiveScroll(tabStrip, '.active', 'horizontal')
const activePath = computed(() =>
  typeof route.meta.activeMenu === 'string' ? route.meta.activeMenu : route.path,
)
const target = (path: string) => ({
  path,
  query: { school: school.value || undefined, ...tabs.value.get(path) },
})
const visited = computed(() =>
  [...tabs.value.keys()].flatMap((path) => props.menus.filter((item) => item.path === path)),
)
watchEffect(() => {
  if (
    principal.value &&
    props.ready &&
    route.matched.length > 0 &&
    !props.current &&
    route.path === '/' &&
    props.menus.length > 0
  ) {
    void router.replace(target(props.menus[0].path))
  }
})
watch(
  [() => route.fullPath, () => props.current, principal],
  ([, current, user]) => {
    drawer.value = false
    if (!user) {
      commandPaletteOpen.value = false
      tabs.value.clear()
      return
    }
    if (!current?.menu && !current?.activeMenu) return
    const query: LocationQuery = {}
    for (const key of filterFields) {
      const value = route.query[key]
      if (typeof value === 'string') query[key] = value
    }
    tabs.value.set(activePath.value, query)
  },
  { immediate: true },
)
async function close(path: string) {
  const paths = visited.value.map((item) => item.path)
  const index = paths.indexOf(path)
  if (activePath.value === path) {
    const destination = paths[index + 1] ?? paths[index - 1]
    if (!destination || await router.push(target(destination)) || activePath.value === path) return
  }
  tabs.value.delete(path)
}
</script>
<template>
  <main v-if="principal && ready && !current && !menus.length" class="login-page">
    <div class="tools flex gap-1.5"><slot name="tools" /></div>
    <div class="grid gap-4">
      <Alert type="error" show-icon :message="t('error.forbidden')" />
      <a href="/">StuHelper · {{ t('common.home') }}</a>
    </div>
  </main>
  <Layout v-else-if="principal"  class="min-h-screen! w-full overflow-x-clip bg-background-deep!">
    <LayoutSider
      v-if="!mobile"
      class="sticky! top-0 h-screen border-e border-border bg-sidebar!"
      collapsible
      :trigger="null"
      :collapsed="collapsed"
      :width="256"
      :collapsed-width="64"
    >
      <div class="flex h-full flex-col">
        <AdminMenu :items="menus" :active-path="activePath" :target="target" :collapsed="collapsed" />
      </div>
    </LayoutSider>
    <Drawer
      v-else
      v-model:open="drawer"
      placement="left"
      :width="304"
      :closable="false"
      :body-style="{ padding: 0 }"
      destroy-on-close
      @after-open-change="focusMenuButton"
    >
      <div
        role="dialog"
        aria-modal="true"
        :aria-label="t('page.framework.title')"
        class="flex h-full flex-col bg-sidebar"
      >
        <AdminMenu
          ref="mobileMenu"
          :items="menus"
          :active-path="activePath"
          :target="target"
          mobile
          @close="drawer = false"
        />
      </div>
    </Drawer>
    <Layout class="min-w-0 bg-background-deep!" :inert="drawer">
      <LayoutHeader v-if="!compact"
        class="sticky! top-0 z-20 flex !h-14 items-center justify-between gap-2 border-b border-border !bg-header/90 !px-3 backdrop-blur-md"
      >
        <div class="flex min-w-0 items-center gap-2">
          <Button
            type="text"
            size="small"
            class="!inline-flex items-center justify-center"
            ref="sidebarToggle"
            :aria-expanded="mobile ? drawer : !collapsed"
            :aria-label="t('shell.sidebar')"
            :title="
              mobile || collapsed
                ? t('preferences.sidebar.expand')
                : t('preferences.sidebar.collapse')
            "
            @click="toggleSidebar"
          >
            <MenuIcon v-if="mobile" class="size-4" aria-hidden="true" />
            <PanelLeftOpen v-else-if="collapsed" class="size-4" aria-hidden="true" />
            <PanelLeftClose v-else class="size-4" aria-hidden="true" />
          </Button>

          <Button
            size="small"
            class="!inline-flex items-center gap-1.5 text-muted-foreground"
            :aria-label="t('shell.command.trigger')"
            data-testid="shell-command-trigger"
            @click="commandPaletteOpen = true"
          >
            <Search class="size-3.5" aria-hidden="true" />
            <span class="hidden lg:inline">{{ t('shell.command.trigger') }}</span>
            <kbd class="hidden rounded border border-border px-1 text-[11px] sm:inline">{{
              commandHotkeyLabel
            }}</kbd>
          </Button>

          <SchoolSwitcher v-if="!mobile && menus.length" :key="principal.id" />
        </div>
        <div class="flex shrink-0 items-center gap-1.5"><slot name="tools" /></div>
      </LayoutHeader>
      <div
        v-if="mobile && menus.length && !compact"
        class="flex items-center gap-2 border-b border-border bg-header/80 px-3 py-1.5"
      >
        <SchoolSwitcher :key="principal.id" />
      </div>
      <div v-if="visited.length && !compact" ref="tabStrip" class="tabs" data-testid="tabs">
        <div v-for="item of visited" :key="item.path" :class="{ active: activePath === item.path }">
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
      <LayoutContent class="min-w-0 overflow-x-clip">
        <div v-if="ready && !current" class="grid justify-items-start gap-3 p-4">
          <Alert type="error" show-icon :message="t('error.forbidden')" />
          <Button type="primary" @click="router.replace(target(menus[0].path))">
            {{ t('shell.backToWorkspace') }}
          </Button>
        </div>
        <RouterView
          v-else-if="current && !defaultSchool"
          :key="JSON.stringify([principal.id, school])"
        />
      </LayoutContent>
    </Layout>
    <CommandPalette
      :key="principal.id"
      v-model:open="commandPaletteOpen"
      :menus="menus"
      :target="target"
    />
  </Layout>
  <main v-else class="login-page">
    <div class="tools flex gap-1.5"><slot name="tools" /></div>
    <slot />
  </main>
</template>

<style>
.tabs,
.tabs > div {
  display: flex;
  align-items: center;
  gap: 8px;
}
.tabs {
  padding: 6px 12px;
  gap: 4px;
  overflow: auto;
  background: var(--header);
  border-block-end: 1px solid var(--border);
}
.tabs > div {
  flex: none;
  padding-inline: 10px;
  border-radius: 8px;
  font-size: 13px;
  color: var(--muted-foreground);
}
.tabs a {
  color: inherit;
  text-decoration: none;
  padding-block: 4px;
}
.tabs button {
  display: grid;
  place-items: center;
  padding: 2px;
  cursor: pointer;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: inherit;
}
.tabs > div:hover,
.tabs button:hover {
  background: var(--accent);
}
.tabs > div.active {
  color: var(--foreground);
  box-shadow: inset 0 -2px var(--primary);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  font-weight: 600;
}
.login-page {
  display: grid;
  place-items: center;
  min-height: 100dvh;
  padding: 4rem 1rem;
  position: relative;
}
.login-page .tools {
  position: absolute;
  inset-block-start: 16px;
  inset-inline-end: 16px;
}
.login-page .signin {
  inline-size: min(100%, 25rem);
}
.signin .ant-card-body {
  padding: clamp(20px, 4vw, 32px);
}
.signin .identity {
  gap: 4px;
  font-size: 15px;
  font-weight: 600;
}
.signin .identity img {
  margin-inline-start: -10px;
}
.signin p,
.signin h1 {
  margin: 0;
}
.signin h1 {
  font-size: 24px;
  font-weight: 600;
}
.signin .login {
  display: grid;
  gap: 14px;
}
.signin .field {
  display: grid;
  gap: 4px;
  color: var(--muted-foreground);
  font-size: 13px;
}
.signin .login [role='alert'] {
  color: var(--destructive);
}
.signin .ant-card-body {
  display: grid;
  gap: 14px;
}
.signin .ant-card-body::before,
.signin .ant-card-body::after {
  display: none;
}
</style>
