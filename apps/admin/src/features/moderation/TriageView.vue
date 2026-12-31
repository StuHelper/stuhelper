<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Drawer, Empty, Select, Spin } from 'ant-design-vue'
import { hasGrant, hasPermission, useErrorText, useRuntime, useScopedQuery } from '@stuhelper/vue-core'
import { filterFields, useFilter } from '../../shared/scope'
import { useModerationPages, useQueueSummary, type ModerationScope, type Schema, type Task } from './api'
import { useWikiSections } from '../wiki/api'
import { queueGrant, wikiGroup, wikiSectionName } from '@stuhelper/client-core'
import WikiSectionFilter from '../wiki/WikiSectionFilter.vue'
import TriageCard from './TriageCard.vue'

const { t, te, locale } = useI18n()
const errorText = useErrorText()
const route = useRoute()
const router = useRouter()
const { authSeq, sessionEpoch, principal } = useRuntime()
const selected = useFilter()
const permission = computed(() => String(route.meta.permission))
const [siteKey] = filterFields
const canProfiles = computed(() => hasGrant(principal.value, permission.value, { module: 'profiles' }))
const grants = computed(() => principal.value?.grants.filter(
  (g) => g.permission === permission.value && queueGrant(g) && g.module !== 'profiles',
) ?? [])
function allowedSites(slug: string) {
  if (principal.value?.is_super_admin) return ['*']
  return grants.value.filter((g) => g.school === '*' || g.school === slug).map((g) => g[siteKey])
}
function allowsQueue(target: ModerationScope) {
  if (target.module !== 'wiki') return hasGrant(principal.value, permission.value, target)
  const board = target.group_id
  if (board && wikiGroup(board.slice(5)) !== board) return false
  // A Wiki collection can intersect a narrower delegation. Match all dimensions on one binding.
  return principal.value?.is_super_admin || grants.value.some((g) =>
    (g.school === '*' || g.school === target.school) &&
    (!target.campus || g.campus === '*' || g.campus === target.campus) &&
    (g.module === '*' || g.module === 'wiki') &&
    (!board || g.group_id === '*' || g.group_id === board),
  )
}
function resolve(slug: string, site?: string, category?: string, board?: string): ModerationScope {
  if (!slug) return canProfiles.value ? { school: '', module: 'profiles' } : { school: '' }
  const options = allowedSites(slug)
  if (!options.length) return canProfiles.value ? { school: '', module: 'profiles' } : { school: '' }
  const location = options.includes('*') || options.includes(site ?? '') ? site : options[0]
  const base = { school: slug, [siteKey]: location }
  if (!category || category === 'profiles') return base
  const target = { ...base, module: category, group_id: category === 'wiki' && board ? board : undefined }
  return allowsQueue(target) ? target : base
}
const requested = computed(() => ({
  school: selected.value.school === '*' ? '' : selected.value.school,
  campus: selected.value.campus === '*' ? undefined : selected.value.campus,
  // An omitted board means all delegated boards, even when useFilter defaults to the first grant.
  group_id: typeof route.query.group_id === 'string' && route.query.group_id !== '*' ? route.query.group_id : undefined,
  module: selected.value.module === '*' ? undefined : selected.value.module,
}))
function resolveSelection() {
  const value = requested.value
  return resolve(value.school, value[siteKey], value.module, value.group_id)
}
// A grants refresh must recheck the selection, not silently switch queues.
const selection = shallowRef(resolveSelection())
watch(() => route.query, () => { selection.value = resolveSelection() })
watch(authSeq, () => {
  if (!selection.value.school && !selection.value.module) selection.value = resolveSelection()
})
const locked = computed(() => {
  if (!hasPermission(principal.value, permission.value)) return true
  const target = selection.value
  if (target.module) return !allowsQueue(target)
  if (!target.school) return false
  const sites = allowedSites(target.school)
  return !sites.includes('*') && !sites.includes(target[siteKey] ?? '*')
})
const scope = computed<ModerationScope>(() => locked.value ? { school: '' } : selection.value)
const ready = computed(() => !!(scope.value.school || scope.value.module))
const filters = ref(false)
const school = ref('')
const site = ref<string>()
const module = ref<string>()
const group = ref('')
const index = ref(0)
const notice = ref('')
const { data: schools } = useScopedQuery(
  'schools',
  async (api) => (await api().GET('/api/v1/schools')).data ?? [],
)
const sections = useWikiSections(() => scope.value.group_id ? scope.value.school : '')
function moduleLabel(value: string) {
  const key = 'page.moderation.modules.' + value
  return te(key) ? t(key) : value
}
const range = computed(() => {
  const { school, campus, module, group_id } = scope.value
  const current = schools.value?.find(s => s.slug === school)
  const board = sections.data.value?.find(s => wikiGroup(s.id) === group_id)
  return [
    current?.name || school,
    school && (current?.campuses?.find(c => c.slug === campus)?.name || campus || t('catalog.allCampuses')),
    module ? moduleLabel(module) : t('page.common.all'),
    group_id && (wikiSectionName(board, locale.value) || t('wiki.section')),
  ].filter(Boolean).join(' · ')
})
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
const summary = useQueueSummary(() => scope.value.school && !scope.value.group_id ? { ...scope.value, module: undefined } : scope.value)
const draft = computed(() => resolve(school.value, site.value, module.value, group.value))
const choices = useQueueSummary(() => filters.value && draft.value.school
  ? { ...draft.value, module: undefined, group_id: undefined } : { school: '' })
const tasks = computed(
  () =>
    rows.data.value?.pages
      .flatMap((page) => page.items)
      .filter((row): row is Task => 'ticket_no' in row) ?? [],
)
const current = computed(() => tasks.value[index.value])
const failure = computed(() => rows.error.value || summary.error.value)
// A 403 purges every query, including the queue and summary. Retain only
// the editor identity and action schema while the same scope revalidates.
const card = shallowRef<{ id: string; revision: number; spec: Schema['KindSpec'] }>()
watch([sessionEpoch, scope], () => {
  card.value = undefined
  index.value = 0
  filters.value = false
  notice.value = ''
}, { flush: 'sync' })
watch([tasks, summary.data, index], ([list, data]) => {
  if (!rows.data.value || !data) return
  index.value = Math.min(index.value, Math.max(0, list.length - 1))
  const item = list[index.value]
  const spec = data.kinds.find((kind) => kind.kind === item?.content_kind)
  card.value = item && spec ? { id: item.id, revision: item.revision, spec } : undefined
}, { immediate: true })
function openFilters() {
  school.value = scope.value.school
  site.value = scope.value[siteKey]
  module.value = scope.value.module
  group.value = scope.value.group_id ?? ''
  filters.value = true
}
function resetSchoolFilters() {
  site.value = allowedSites(school.value).includes('*') ? undefined : siteChoices.value[0]?.slug
  module.value = undefined
  group.value = ''
}
function apply() {
  filters.value = false
  void router.replace({
    query: { school: draft.value.school, campus: draft.value.campus, module: draft.value.module, group_id: draft.value.group_id },
  })
}
async function move(step: number) {
  notice.value = ''
  const next = index.value + step
  if (next >= tasks.value.length && rows.hasNextPage.value) await rows.fetchNextPage()
  if (tasks.value[next]) index.value = next
  else if (step > 0) index.value = 0
}
async function reload(conflict?: boolean) {
  notice.value = conflict ? t('page.moderation.triageConflict') : ''
  // Successful decisions already invalidate the queue in the mutation.
  if (conflict !== false) await Promise.all([rows.refetch(), summary.refetch()])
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
      <small v-if="ready" class="w-full text-muted-foreground">{{ range }}</small>
    </header>
    <Alert v-if="locked" type="error" :message="t('error.forbidden')" role="alert" />
    <template v-else>
      <Alert v-if="notice" type="warning" :message="notice" role="alert" />
      <Button v-if="!ready" @click="openFilters">{{ t('catalog.chooseSchool') }}</Button>
      <div v-else-if="failure" role="alert">
        {{ errorText(failure) }} <Button @click="reload()">{{ t('page.common.retry') }}</Button>
      </div>
      <TriageCard
        v-else-if="card"
        :key="card.id + ':' + card.revision"
        :id="card.id"
        :spec="card.spec"
        :first="index === 0"
        :only="tasks.length === 1 && !rows.hasNextPage.value"
        @move="move"
        @reload="reload"
      />
      <Spin v-else-if="rows.isFetching.value || summary.isFetching.value" />
      <Empty v-else :description="t('page.moderation.empty')">
        <Button @click="reload()">{{ t('page.common.refresh') }}</Button>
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
          @change="module = undefined; group = ''"
          :aria-label="t('scope.campus')"
          :options="siteChoices.map((c) => ({ value: c.slug, label: c.name }))"
        />
        <label>{{ t('page.moderation.module') }}</label>
        <Select
          v-model:value="module" :disabled="!school"
          @change="group = ''"
          allow-clear
          :aria-label="t('page.moderation.module')"
          :options="
            choices.data.value?.modules.filter((value) => value !== 'profiles').map((value) => ({
              value,
              label: moduleLabel(value),
            }))
          "
        />
        <WikiSectionFilter v-if="module === 'wiki' && school" v-model="group" :school="school" :campus="site" />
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
  min-block-size: 52px;
  flex-wrap: wrap;
}
@media (min-width: 768px) {
  header {
    inset-block-start: 56px;
  }
}
</style>
