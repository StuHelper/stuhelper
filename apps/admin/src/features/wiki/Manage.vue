<script setup lang="ts">
import { useElementSize } from '@vueuse/core'
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, Space, Table, Tag, Tabs, TabPane } from 'ant-design-vue'
import { allowsModeration, wikiGroup } from '@stuhelper/client-core'
import { errorCode, useDebouncedValue, useFormat, useRuntime, useSchoolScope } from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { stateColor } from '../../shared/ui/state-color'
import { retryPages } from '../../shared/editing'
import { useWikiBrowse, useWikiSections, useWikiPage, useWikiRouteCode, type Action, type Revision } from './api'
import WikiPatrol from './WikiPatrol.vue'
import WikiActionDialog from './WikiActionDialog.vue'

const route = useRoute()
const { t, locale } = useI18n()
const format = useFormat()
const { client, sessionEpoch, principal } = useRuntime()
const school = useSchoolScope()
const routeCode = useWikiRouteCode()
const q = ref('')
const input = ref('')
const code = ref('')
const valid = computed(() => /^[1-9]\d{9}$/.test(input.value.trim()))
const query = useDebouncedValue(() => q.value.trim(), { resetOn: () => school.value })
const { tree, search } = useWikiBrowse(() => school.value, () => query.value)
const list = computed(() => query.value ? search : tree)
const directory = computed(() => (tree.data.value?.pages ?? []).filter(page =>
  allowsModeration(principal.value, 'wiki.moderate', {
    school: school.value, module: 'wiki', campus: page.campus, section_id: page.section_id,
  })))
const allowed = computed(() => new Set(directory.value.map(page => page.id)))
// Only a campus delegation for the hit's section can make the tree relevant.
const campusGroups = computed(() => new Set(principal.value?.grants.filter(g =>
  g.permission === 'wiki.moderate' && g.campus !== '*' &&
  (g.school === '*' || g.school === school.value) && (g.module === '*' || g.module === 'wiki'),
).map(g => g.group_id)))
const results = computed(() => {
  if (!query.value) return { rows: directory.value, needsTree: false }
  let needsTree = false
  const hits = search.data.value?.pages.flatMap(p => p.items) ?? []
  const rows = hits.filter(item => {
    // Hits omit campus. A school-wide grant on this section is sufficient.
    if (allowsModeration(principal.value, 'wiki.moderate', {
      school: school.value, module: 'wiki', section_id: item.section_id,
    })) return true
    if (!campusGroups.value.has('*') && !campusGroups.value.has(wikiGroup(item.section_id) ?? '*')) return false
    needsTree = true
    return !tree.error.value && allowed.value.has(item.id)
  })
  return { rows, needsTree }
})
const listError = computed(() => list.value.error.value ?? (results.value.needsTree ? tree.error.value : null))
const listPending = computed(() => list.value.isPending.value || (results.value.needsTree && tree.isPending.value))
function retryList() {
  if (query.value) void retryPages(search)
  else void tree.refetch()
  if (query.value && tree.error.value) void tree.refetch()
}
const detail = useWikiPage(() => school.value && code.value
  ? { school: school.value, short_code: code.value }
  : undefined)
const page = computed(() => detail.isSuccess.value && !detail.isFetching.value ? detail.data.value : undefined)
const versions = computed(() => new Map(page.value?.revisions.map(r => [r.id, r.version_no])))
const active = computed(() => page.value?.revisions.find((r) => r.id === page.value?.active_revision_id))
const section = computed(() => {
  const names = tree.data.value?.sections.find((s) => s.id === page.value?.section_id)?.names
  return names?.[locale.value] || names?.['zh-CN'] || page.value?.section_id
})
const impact = computed(() => t('wiki.impact', {
  direct: page.value?.visible_direct_children, total: page.value?.visible_descendants,
}))
const tab = ref('pages')
const patrolSections = useWikiSections(() => tab.value === 'patrol' ? school.value : '')
const receipt = ref('')
const conflict = ref(false)
const dialog = shallowRef<{ action: Action; revision?: Revision }>()
watch([school, sessionEpoch], () => {
  q.value = input.value = code.value = ''
  receipt.value = ''
  conflict.value = false
  dialog.value = undefined
}, { flush: 'sync' })
watch([routeCode, () => route.query.tab], ([value, pane]) => {
  tab.value = pane === 'patrol' ? 'patrol' : 'pages'
  input.value = code.value = value
  receipt.value = ''
  conflict.value = false
}, { immediate: true })
watch(page, () => (dialog.value = undefined), { flush: 'sync' })

function select(value: string) {
  if (!/^[1-9]\d{9}$/.test(value)) return
  receipt.value = ''
  conflict.value = false
  input.value = value
  if (code.value === value) void detail.refetch()
  else code.value = value
}
function refresh(stale: boolean, message?: string) {
  receipt.value = message || ''
  dialog.value = undefined
  conflict.value = stale
  void detail.refetch()
  for (const name of ['admin-wiki-tree', 'admin-wiki-search'])
    void client.invalidateQueries({ queryKey: [name] })
}
const historyPane = useTemplateRef('historyPane')
const { width: historyWidth } = useElementSize(historyPane)
const compactHistory = computed(() => !!historyWidth.value && historyWidth.value < 640)
const columns = computed(() => [
  ...(compactHistory.value ? [{ key: 'summary', title: t('wiki.version'), width: 180 }] :
    [{ dataIndex: 'version_no', title: t('wiki.version') }, { dataIndex: 'title', title: t('wiki.article') }]),
  { key: 'origin', title: t('wiki.origin') },
  { key: 'published', title: t('page.moderation.publishedAt') },
  { key: 'suppressed', title: t('wiki.suppression') },
  { key: 'checked', title: t('wiki.checkedAt') },
  { key: 'inherited', title: t('wiki.checkedFrom') },
  { key: 'actions', title: t('page.common.operation'), fixed: 'right' as const, width: compactHistory.value ? 110 : 144 },
])
</script>

<template>
  <AdminPage :title="t('wiki.title')">
    <Alert v-if="!school" type="info" show-icon :message="t('wiki.selectSchool')" />
    <Tabs v-else v-model:active-key="tab" destroy-inactive-tab-pane>
      <TabPane key="pages" :tab="t('wiki.pages')">
      <div class="grid min-w-0 gap-4">
      <form class="flex flex-wrap items-center gap-2" @submit.prevent="select(input.trim())">
        <Input v-model:value="input" name="short_code" inputmode="numeric" class="max-w-56"
          :maxlength="10" :placeholder="t('wiki.code')" :aria-label="t('wiki.code')" />
        <Button type="primary" html-type="submit" :disabled="!valid">{{ t('wiki.lookup') }}</Button>
        <span class="text-muted-foreground">{{ t('wiki.lookupHint') }}</span>
      </form>
      <div class="grid min-w-0 items-start gap-4 xl:grid-cols-[16rem_minmax(0,1fr)]">
        <Card size="small" :title="t('wiki.browse')">
          <Input v-model:value="q" name="q" allow-clear :maxlength="150" :placeholder="t('page.common.search')" />
          <LoadState
            :status="listError ? 'error' : listPending ? 'loading' : 'ready'"
            :error="errorCode(listError)" :empty="!results.rows.length && !(query && search.hasNextPage.value)" retain-rows
            @retry="retryList"
          >
            <div class="mt-2 grid max-h-96 grid-cols-1 gap-1 overflow-auto">
              <Button
                v-for="item in results.rows" :key="item.id" :type="code === item.short_code ? 'primary' : 'text'"
                class="grid! h-auto! min-w-0 grid-cols-1 gap-0.5 py-1.5! text-start! whitespace-normal!"
                @click="select(item.short_code)"
              >
                <span class="[overflow-wrap:anywhere]">{{ item.title }}</span>
                <code class="text-xs">{{ item.short_code }}</code>
              </Button>
            </div>
          </LoadState>
          <Button v-if="query && search.hasNextPage.value" :loading="search.isFetchingNextPage.value"
            @click="search.fetchNextPage()">{{ t('page.common.loadMore') }}</Button>
        </Card>
        <div v-if="code" ref="historyPane" class="grid min-w-0 gap-3">
          <Alert v-if="receipt" show-icon type="success" :message="receipt" />
          <Alert v-if="conflict" show-icon type="warning" role="alert" :message="t('wiki.conflict')" />
          <LoadState :status="detail.error.value ? 'error' : page ? 'ready' : 'loading'"
            :error="errorCode(detail.error.value)" @retry="detail.refetch()">
            <Card v-if="page" :title="active?.title || page.short_code" size="small">
              <div class="grid min-w-0 gap-3">
                <Space wrap>
                  <code>{{ page.short_code }}</code>
                  <Tag :color="stateColor(page.state)">{{ t('wiki.state.' + page.state) }}</Tag>
                  <span>{{ t('wiki.section') }} · {{ section }}</span>
                  <span>{{ t('scope.campus') }} · {{ page.campus || t('wiki.schoolWide') }}</span>
                  <span>{{ t('page.common.revisionValue', { value: page.revision }) }}</span>
                  <span v-if="active">{{ t('wiki.version') }} · {{ active.version_no }}</span>
                  <Tag v-if="active" data-testid="wiki-active-check">{{ t(active.suppressed ? 'wiki.suppressed' : active.checked_at ? 'wiki.checked' : 'wiki.unchecked') }}</Tag>
                  <Tag>{{ page.ai_hold ? t('wiki.hold') : t('wiki.noHold') }}</Tag>
                </Space>
                <p class="rounded border border-border p-3">{{ impact }}</p>
                <Space wrap>
                  <Tag>{{ t('wiki.' + page.protection) }}</Tag>
                  <Button v-if="page.state !== 'removed'" @click="dialog = { action: 'protection' }">{{ t('wiki.protection') }}</Button>
                  <Button v-if="page.state === 'published'" danger @click="dialog = { action: 'hide' }">{{ t('wiki.hide') }}</Button>
                  <Button v-if="page.state === 'hidden' && active && !active.suppressed"
                    @click="dialog = { action: 'restore' }">{{ t('wiki.restore') }}</Button>
                </Space>
                <Table row-key="id" size="small" :scroll="{ x: 1050 }" :columns="columns"
                  :data-source="page.revisions" :pagination="false">
                  <template #bodyCell="{ column, record }">
                    <template v-if="column.key === 'summary'">
                      <b>v{{ record.version_no }}</b> · <span class="[overflow-wrap:anywhere]">{{ record.title }}</span>
                    </template>
                    <template v-else-if="column.key === 'published'">{{ format.dateTime(record.published_at) }}</template>
                    <template v-else-if="column.key === 'origin'">{{ t('wiki.origin.' + record.origin) }}</template>
                    <template v-else-if="column.key === 'checked'">{{ record.checked_at ? format.dateTime(record.checked_at) : '—' }}</template>
                    <template v-else-if="column.key === 'inherited'">
                      {{ versions.get(record.checked_from_revision_id) ?? '—' }}
                    </template>
                    <Tag v-else-if="column.key === 'suppressed'" :color="record.suppressed ? 'red' : undefined">
                      {{ record.suppressed ? t('wiki.suppressed') : t('wiki.notSuppressed') }}
                    </Tag>
                    <div v-else-if="column.key === 'actions'" class="grid min-w-0 gap-1 [&_button]:h-auto! [&_button]:whitespace-normal!">
                      <Button v-if="!record.suppressed && record.id !== page.active_revision_id && ['published', 'hidden'].includes(page.state)"
                        size="small" @click="dialog = { action: 'rollback', revision: record as Revision }">{{ t('wiki.rollback') }}</Button>
                      <Button v-if="!record.suppressed" danger size="small"
                        @click="dialog = { action: 'suppress', revision: record as Revision }">{{ t('wiki.suppress') }}</Button>
                      <Button size="small" @click="dialog = { action: 'history', revision: record as Revision }">{{ t('wiki.history') }}</Button>
                    </div>
                  </template>
                </Table>
              </div>
            </Card>
          </LoadState>
        </div>
      </div>
    </div>
      </TabPane>
      <TabPane key="patrol" :tab="t('wiki.patrol')">
        <Alert v-if="patrolSections.error.value" type="error" :message="t('error.internal')">
          <template #action><Button @click="patrolSections.refetch()">{{ t('page.common.retry') }}</Button></template>
        </Alert>
        <WikiPatrol :key="school + sessionEpoch" :school="school" :sections="patrolSections.data.value || []" />
      </TabPane>
    </Tabs>
    <WikiActionDialog v-if="dialog && page" :page="page" v-bind="dialog" :impact="impact"
      @close="dialog = undefined" @refresh="refresh" />
  </AdminPage>
</template>
