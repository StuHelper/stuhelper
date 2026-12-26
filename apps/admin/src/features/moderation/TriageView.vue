<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Drawer, Empty, Select, Spin } from 'ant-design-vue'
import { useErrorText, useRuntime, useScopedQuery } from '@stuhelper/vue-core'
import { useFilter } from '../../shared/scope'
import { useModerationPages, useQueueSummary, type Task } from './api'
import WikiSectionFilter from '../wiki/WikiSectionFilter.vue'
import TriageCard from './TriageCard.vue'

const { t } = useI18n()
const errorText = useErrorText()
const route = useRoute()
const router = useRouter()
const { sessionEpoch, denialEpoch, principal } = useRuntime()
const selected = useFilter()
const scope = computed(() => ({
  school: selected.value.school === '*' ? '' : selected.value.school,
  campus: selected.value.campus === '*' ? undefined : selected.value.campus,
  group_id: selected.value.module === 'wiki' && selected.value.group_id.startsWith('wiki.') ? selected.value.group_id : undefined,
  module: selected.value.module === '*' ? undefined : selected.value.module,
}))
const locked = ref(false)
const filters = ref(false)
const school = ref('')
const campus = ref<string>()
const module = ref<string>()
const group = ref('')
const index = ref(0)
const notice = ref('')
const { data: schools } = useScopedQuery(
  'schools',
  async (api) => (await api().GET('/api/v1/schools')).data ?? [],
)
const campuses = computed(() => schools.value?.find((s) => s.slug === school.value)?.campuses ?? [])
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
const summary = useQueueSummary(() => scope.value)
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
watch(scope, () => {
  index.value = 0
  notice.value = ''
})
watch(tasks, (list) => {
  index.value = Math.min(index.value, Math.max(0, list.length - 1))
})
function openFilters() {
  school.value = scope.value.school
  campus.value = scope.value.campus
  module.value = scope.value.module
  group.value = scope.value.group_id ?? ''
  filters.value = true
}
function resetSchoolFilters() {
  campus.value = undefined
  module.value = undefined
  group.value = ''
}
function apply() {
  filters.value = false
  void router.replace({
    query: { school: school.value, campus: campus.value, module: module.value, group_id: module.value === 'wiki' ? group.value || '*' : undefined },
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
      <Button v-if="!scope.school" @click="openFilters">{{ t('catalog.chooseSchool') }}</Button>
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
          :options="
            schools
              ?.filter(
                (s) =>
                  principal?.is_super_admin ||
                  principal?.grants.some(
                    (g) =>
                      g.permission === route.meta.permission &&
                      (g.school === '*' || g.school === s.slug),
                  ),
              )
              .map((s) => ({ value: s.slug, label: s.name }))
          "
          @change="resetSchoolFilters"
        />
        <label>{{ t('scope.campus') }}</label>
        <Select
          v-model:value="campus"
          allow-clear
          :aria-label="t('scope.campus')"
          :options="campuses.map((c) => ({ value: c.slug, label: c.name }))"
        />
        <label>{{ t('page.moderation.module') }}</label>
        <Select
          v-model:value="module"
          @change="group = ''"
          allow-clear
          :aria-label="t('page.moderation.module')"
          :options="
            summary.data.value?.modules.map((value) => ({
              value,
              label: t('page.moderation.modules.' + value),
            }))
          "
        />
        <WikiSectionFilter v-if="module === 'wiki' && school" v-model="group" :school="school" />
        <Button html-type="submit" type="primary" :disabled="!school">{{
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
