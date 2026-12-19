<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Alert, Button } from 'ant-design-vue'
import { PanelLeftClose, PanelLeftOpen, X, School } from 'lucide-vue-next'
import type { ClientRoute, RouteMeta } from '@stuhelper/client-core'
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import logo from '../../../assets/logo/mark.svg'

const props = defineProps<{ menus: ClientRoute[]; current?: RouteMeta; ready: boolean }>()
const { t } = useI18n()
const { principal } = useRuntime()
const route = useRoute()
const router = useRouter()
const school = useSchoolScope()
const input = ref('')
const collapsed = ref(false)
const tabs = ref<string[]>([])
const schools = computed(() => [
  ...new Set(principal.value?.grants.map((g) => g.school).filter((s) => s !== '*')),
])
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
watch(
  school,
  (value) => {
    input.value = value
  },
  { immediate: true },
)
const target = (path: string) => ({ path, query: { school: school.value || undefined } })
const visited = computed(() =>
  tabs.value.flatMap((path) => props.menus.filter((item) => item.path === path)),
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
  [() => route.path, () => props.current, principal],
  ([path, current, user]) => {
    if (!user) tabs.value = []
    else if (current?.menu && !tabs.value.includes(path)) tabs.value.push(path)
  },
  { immediate: true },
)
function close(path: string) {
  const paths = visited.value.map((item) => item.path)
  const index = paths.indexOf(path)
  if (route.path === path) void router.push(target(paths[index + 1] ?? paths[index - 1]))
  tabs.value = tabs.value.filter((item) => item !== path)
}
</script>
<template>
  <header class="top">
    <Button
      v-if="principal"
      type="text"
      :aria-label="t('shell.sidebar')"
      :aria-expanded="!collapsed"
      @click="collapsed = !collapsed"
    >
      <PanelLeftOpen v-if="collapsed" :size="20" />
      <PanelLeftClose v-else :size="20" />
    </Button>
    <strong>
      <img :src="logo" width="34" alt="" />
      StuHelper · {{ t('common.admin') }}
    </strong>
    <form v-if="principal" class="row school" @submit.prevent="school = input === '*' ? '' : input">
      <School :size="18" />
      <input
        v-model.trim="input"
        list="schools"
        maxlength="100"
        name="school"
        :aria-label="t('scope.school')"
        :placeholder="t('scope.global')"
      />
      <datalist id="schools"><option v-for="id of schools" :key="id" :value="id" /></datalist>
      <Button html-type="submit">{{ t('shell.switch') }}</Button>
    </form>
    <slot name="tools" />
  </header>
  <div v-if="principal" class="workspace">
    <nav v-if="!collapsed">
      <RouterLink v-for="item in menus" :key="item.path" :to="target(item.path)">
        {{ t(item.meta.title) }}
      </RouterLink>
    </nav>
    <main>
      <div class="tabs" data-testid="tabs">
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
      <section class="page">
        <h1 v-if="current">{{ t(current.title) }}</h1>
        <Alert v-if="ready && !current" type="error" show-icon :message="t('error.forbidden')" />
        <RouterView v-else-if="current && !defaultSchool" />
      </section>
    </main>
  </div>
  <slot v-else />
</template>
