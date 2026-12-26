<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Drawer, Empty, Select, Spin } from 'ant-design-vue'
import { hasGrant, useErrorText, useRuntime, useScopedQuery } from '@stuhelper/vue-core'
import { filterFields, useFilter } from '../../shared/scope'
import { useModerationPages, useQueueSummary, type ModerationScope, type Task } from './api'
import TriageCard from './TriageCard.vue'

const { t } = useI18n()
const errorText = useErrorText()
const route = useRoute()
const router = useRouter()
const { authSeq, sessionEpoch, denialEpoch, principal } = useRuntime()
const selected = useFilter()
const permission = computed(() => String(route.meta.permission))
const [siteKey] = filterFields
const canProfiles = computed(() => hasGrant(principal.value, permission.value, { module: 'profiles' }))
const grants = computed(() => principal.value?.grants.filter(
  (g) => g.permission === permission.value && g.group_id === '*' && g.module !== 'profiles',
) ?? [])
function allowedSites(slug: string) {
  if (principal.value?.is_super_admin) return ['*']
  return grants.value.filter((g) => g.school === '*' || g.school === slug).map((g) => g[siteKey])
}
function resolve(slug: string, site?: string, category?: string): ModerationScope {
  if (!slug) return canProfiles.value ? { school: '', module: 'profiles' } : { school: '' }
  const options = allowedSites(slug)
  if (!options.length) return canProfiles.value ? { school: '', module: 'profiles' } : { school: '' }
  const location = options.includes('*') || options.includes(site ?? '') ? site : options[0]
  const target = { school: slug, [siteKey]: location }
  return {
    ...target,
    module: category && category !== 'profiles' && hasGrant(principal.value, permission.value, { ...target, module: category })
      ? category : undefined,
  }
}
const requested = computed(() => ({
  school: selected.value.school === '*' ? '' : selected.value.school,
  campus: selected.value.campus === '*' ? undefined : selected.value.campus,
  module: selected.value.module === '*' ? undefined : selected.value.module,
}))
const scope = computed(() => {
  const value = requested.value
  return resolve(value.school, value[siteKey], value.module)
})
const ready = computed(() => !!(scope.value.school || scope.value.module))
const locked = ref(false)
const filters = ref(false)
const school = ref('')
const site = ref<string>()
const module = ref<string>()
const index = ref(0)
const notice = ref('')
const { data: schools } = useScopedQuery(
  'schools',
  async (api) => (await api().GET('/api/v1/schools')).data ?? [],
)
const sites = computed(() => schools.value?.find((s) => s.slug === school.value)?.campuses ?? [])
const siteChoices = computed(() => {
  const options = allowedSites(school.value)
  return sites.value.filter((item) => options.includes('*') || options.includes(item.slug))
})
const schoolChoices = computed(() => [
  ...(canProfiles.value ? [{ value: '', label: t('page.moderation.modules.profiles') }] : []),
  ...(schools.value ?? []).filter((s) => allowedSites(s.slug).length)
    .map((s) => ({ value: s.slug, label: s.name })),
])
const rows = useModerationPages(
  'queue',
  () => scope.value,
  () => ({
    module: scope.value.module ?? '',
    state: 'waiting',
    content_kind: '',
    category: '',
    q: '',
  }),
)
const summary = useQueueSummary(() => scope.value.school ? { ...scope.value, module: undefined } : scope.value)
const draft = computed(() => resolve(school.value, site.value, module.value))
const choices = useQueueSummary(() => filters.value && draft.value.school
  ? { ...draft.value, module: undefined } : { school: '' })
const tasks = computed(
  () =>
    rows.data.value?.pages
      .flatMap((page) => page.items)
      .filter((row): row is Task => 'ticket_no' in row) ?? [],
)
const current = computed(() => tasks.value[index.value])
const failure = computed(() => rows.error.value || summary.error.value)
const spec = computed(() =>
  summary.data.value?.kinds.find((k) => k.kind === current.value?.content_kind),
)
watch(
  [sessionEpoch, denialEpoch],
  () => {
    locked.value = true
    filters.value = false
    notice.value = ''
  },
  { flush: 'sync' },
)
watch(authSeq, () => {
  if (principal.value) locked.value = false
})
watch(scope, () => {
  index.value = 0
  notice.value = ''
})
watch(tasks, (list) => {
  index.value = Math.min(index.value, Math.max(0, list.length - 1))
})
function openFilters() {
  school.value = scope.value.school
  site.value = scope.value[siteKey]
  module.value = scope.value.module
  filters.value = true
}
function resetSchoolFilters() {
  site.value = allowedSites(school.value).includes('*') ? undefined : siteChoices.value[0]?.slug
  module.value = undefined
}
function apply() {
  filters.value = false
  void router.replace({
    query: { ...draft.value },
  })
}
async function move(step: number) {
  notice.value = ''
  const next = index.value + step
  if (next >= tasks.value.length && rows.hasNextPage.value) await rows.fetchNextPage()
  if (tasks.value[next]) index.value = next
  else if (step > 0) index.value = 0
}
async function reload(conflict = false) {
  notice.value = conflict ? t('page.moderation.triageConflict') : ''
  await Promise.all([rows.refetch(), summary.refetch()])
}
</script>

<template>
  <main class="triage">
    <header>
      <RouterLink :to="{ path: '/moderation/queue', query: route.query }">{{
        t('page.moderation.table')
      }}</RouterLink>
      <strong aria-live="polite"
        >{{ current ? index + 1 : 0 }} / {{ tasks.length
        }}{{ rows.hasNextPage.value ? '+' : '' }}</strong
      >
      <Button :disabled="locked" @click="openFilters">{{ t('page.moderation.filters') }}</Button>
    </header>
    <Alert v-if="locked" type="error" :message="t('error.forbidden')" role="alert" />
    <template v-else>
      <Alert v-if="notice" type="warning" :message="notice" role="alert" />
      <Button v-if="!ready" @click="openFilters">{{ t('catalog.chooseSchool') }}</Button>
      <div v-else-if="failure" role="alert">
        {{ errorText(failure) }} <Button @click="reload()">{{ t('page.common.retry') }}</Button>
      </div>
      <TriageCard
        v-else-if="current && spec"
        :key="current.id + ':' + current.revision"
        :id="current.id"
        :spec="spec"
        :first="index === 0"
        :only="tasks.length === 1 && !rows.hasNextPage.value"
        @move="move"
        @reload="reload"
      />
      <Spin v-else-if="rows.isFetching.value || summary.isFetching.value" />
      <Empty v-else :description="t('page.moderation.empty')">
        <Button @click="reload()">{{ t('page.common.retry') }}</Button>
      </Empty>
    </template>
    <Drawer
      v-model:open="filters"
      placement="bottom"
      height="auto"
      :title="t('page.moderation.filters')"
    >
      <form class="grid gap-3" @submit.prevent="apply">
        <label>{{ t('scope.school') }}</label>
        <Select
          v-model:value="school"
          :aria-label="t('scope.school')"
          :options="schoolChoices"
          @change="resetSchoolFilters"
        />
        <label>{{ t('scope.campus') }}</label>
        <Select
          v-model:value="site"
          :disabled="!school"
          :allow-clear="allowedSites(school).includes('*')"
          @change="module = undefined"
          :aria-label="t('scope.campus')"
          :options="siteChoices.map((c) => ({ value: c.slug, label: c.name }))"
        />
        <label>{{ t('page.moderation.module') }}</label>
        <Select
          v-model:value="module" :disabled="!school"
          allow-clear
          :aria-label="t('page.moderation.module')"
          :options="
            choices.data.value?.modules.filter((value) => value !== 'profiles').map((value) => ({
              value,
              label: t('page.moderation.modules.' + value),
            }))
          "
        />
        <Button html-type="submit" type="primary" :disabled="!(draft.school || draft.module)">{{
          t('page.moderation.applyFilters')
        }}</Button>
      </form>
    </Drawer>
  </main>
</template>

<style scoped>
.triage {
  display: grid;
  gap: 0.75rem;
  max-inline-size: 44rem;
  margin-inline: auto;
  padding-inline: 0.75rem;
  overflow-wrap: anywhere;
}
header {
  position: sticky;
  inset-block-start: 0;
  z-index: 2;
  background: var(--header);
  display: flex;
  align-items: center;
  justify-content: space-between;
  block-size: 52px;
}
@media (min-width: 768px) {
  header {
    inset-block-start: 56px;
  }
}
</style>
