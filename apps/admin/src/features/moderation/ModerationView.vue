<script setup lang="ts">
import { nextTick, computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useCategoryLabel } from './violationCategories'
import { Alert, Button, Card, Checkbox, Drawer, Empty, Space, Table, Tag } from 'ant-design-vue'
import { useFormat, errorCode, useRuntime } from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { isModerationShortcut } from '../../shared/ui/moderationShortcuts'
import { stateColor } from '../../shared/ui/state-color'
import { useModerationRows } from './moderationRows'
import { isModerationScopeReady, type Task } from './api'
import CategoryCounts from './CategoryCounts.vue'
import ModerationFilters from './ModerationFilters.vue'
import ModerationBatch from './ModerationBatch.vue'
import DecisionPanel from './DecisionPanel.vue'

const props = withDefaults(defineProps<{ embedded?: boolean; mode?: 'content' | 'queue' }>(), {
  mode: 'content',
})
const { t } = useI18n()
const categoryLabel = useCategoryLabel()
const format = useFormat()
const queue = props.mode === 'queue'
const route = useRoute()
const router = useRouter()
const media = window.matchMedia('(min-width: 1024px)')
const splitPane = ref(media.matches)
const categoryCounts = useTemplateRef('categoryCounts')
const decisionPanel = useTemplateRef('decisionPanel')
const panelBusy = ref(false)
const panelDirty = ref(false)
const batchBusy = ref(false)
const chosen = ref<string[]>([])
const lastResult = ref('')
const autoNext = ref(queue)
const nextAfterDecision = ref<string>()
const { scope, rows, items, tasks, entries, filters, applied, submit } = useModerationRows(
  props.mode,
)
const wikiSelection = computed(() => {
  const first = tasks.value.find(row => chosen.value.includes(row.id))
  return first && first.module === 'wiki'
})
function chooseRows(keys: (string | number)[]) {
  const selected = tasks.value.filter(row => keys.includes(row.id) && row.content_kind !== 'wiki_report')
  const wiki = wikiSelection.value ?? (selected[0]?.module === 'wiki')
  chosen.value = selected.filter(row => (row.module === 'wiki') === wiki).slice(0, 20).map(row => row.id)
}
const selected = ref('')
const { principal } = useRuntime()
const locked = computed(() => panelBusy.value || panelDirty.value || batchBusy.value)
const scopeReady = computed(() => isModerationScopeReady(props.mode, scope.value))
const canModerateProfiles = computed(() => {
  const p = principal.value
  if (!p) return false
  if (p.is_super_admin) return true
  return p.grants.some(
    (g) =>
      g.permission === 'moderation.decide' &&
      g.school === '*' &&
      g.campus === '*' &&
      g.group_id === '*' &&
      (g.module === '*' || g.module === 'profiles'),
  )
})
const availableModules = computed(() => {
  const fromSummary = categoryCounts.value?.modules ?? []
  if (scope.value.school || fromSummary.length > 0) return fromSummary
  return canModerateProfiles.value ? ['profiles'] : []
})

function syncLayout() {
  if (!locked.value) splitPane.value = media.matches
}
watch(locked, syncLayout)
media.addEventListener('change', syncLayout)
function canLeave() {
  return (
    !panelBusy.value &&
    !batchBusy.value &&
    (!panelDirty.value || window.confirm(t('page.common.leaveUnsaved')))
  )
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate((to, from) => {
  if (
    to.query.school !== from.query.school ||
    to.query.campus !== from.query.campus ||
    to.query.module !== from.query.module || to.query.group_id !== from.query.group_id ||
    to.query.selected !== from.query.selected
  )
    return canLeave()
})
watch(
  () => JSON.stringify([scope.value, applied.value]),
  () => {
    chosen.value = []
    selected.value = ''
    lastResult.value = ''
  },
)
watch(
  [items, () => route.query.selected, () => rows.isFetching.value, () => rows.hasNextPage.value],
  ([list, id, fetching, hasNext]) => {
    if (!id) selected.value = ''
    else if (list.some((row) => row.id === id)) selected.value = String(id)
    else if (selected.value !== id) {
      selected.value = ''
      if (!fetching && !hasNext) {
        void router.replace({ query: { ...route.query, selected: undefined } })
      }
    }
  },
  { immediate: true },
)
function open(id: string) {
  if (id === selected.value || panelBusy.value || batchBusy.value) return
  void router.replace({ query: { ...route.query, selected: id || undefined } })
}
function close() {
  open('')
}
function neighbour(step: number) {
  const index = items.value.findIndex((row) => row.id === selected.value)
  return index === -1 ? undefined : items.value[index + step]
}
function move(step: number) {
  const row = selected.value ? neighbour(step) : items.value[0]
  if (row) open(row.id)
}
async function search() {
  const previous = scope.value.module
  await submit()
  // Changing the module already requests its own summary.
  if (scope.value.module === previous) await categoryCounts.value?.reload()
}
async function refreshQueue() {
  await Promise.all([rows.refetch(), categoryCounts.value?.reload()])
  pruneSelection()
}
function pruneSelection() {
  chosen.value = chosen.value.filter((id) =>
    tasks.value.some((task) => task.id === id && task.state === 'waiting'),
  )
}
async function afterBatch() {
  await nextTick()
  pruneSelection()
  close()
}
async function decided(message: string) {
  const current = selected.value
  const following = nextAfterDecision.value ?? neighbour(1)?.id
  lastResult.value = message
  // The mutation observer publishes its idle state after the success callback.
  await nextTick()
  pruneSelection()
  if (current !== selected.value || !autoNext.value || rows.error.value) return
  const available = items.value.filter(
    (row) => row.id !== current && (!queue || row.state === 'waiting'),
  )
  open((available.find((row) => row.id === following) ?? available[0])?.id ?? '')
}
function shortcut(event: KeyboardEvent) {
  const panel = decisionPanel.value
  if ((panel?.previewZoomOpen || panel?.revealOpen) && event.key === 'Escape') {
    event.preventDefault()
    panel.dismissModal()
    return
  }
  if (
    !isModerationShortcut(event) ||
    panel?.revealOpen ||
    panel?.previewZoomOpen ||
    batchBusy.value ||
    panelBusy.value ||
    chosen.value.length
  )
    return
  const key = event.key.toLowerCase()
  if (key === 'j' || key === 'k') move(key === 'j' ? 1 : -1)
  else if (key === 'a' && panel) panel.quickApprove()
  else if ((key === 'r' || key === 'h') && panel) panel.focusReject(key === 'h')
  else if (key === ' ' && panel) panel.togglePreviewZoom()
  else return
  event.preventDefault()
}
window.addEventListener('keydown', shortcut)
onBeforeUnmount(() => {
  media.removeEventListener('change', syncLayout)
  window.removeEventListener('keydown', shortcut)
})
function pending(busy: boolean, dirty: boolean) {
  if (busy && !panelBusy.value) nextAfterDecision.value = neighbour(1)?.id
  panelBusy.value = busy
  panelDirty.value = dirty
}
const taskColumns = computed(() => [
  { key: 'kind', title: t('page.moderation.taskType'), width: 175 },
  { key: 'category', title: t('page.moderation.category') },
  { key: 'reason', title: t('page.moderation.submissionNote'), ellipsis: true },
  { key: 'state', title: t('page.common.status') },
  { key: 'updated', title: t('page.common.updatedAt') },
  { key: 'action', title: t('page.common.operation') },
])
const entryColumns = computed(() => [
  { key: 'title', title: t('page.moderation.content'), ellipsis: true },
  { key: 'kind', title: t('page.moderation.contentKind') },
  { key: 'state', title: t('page.common.status') },
  { key: 'published', title: t('page.moderation.publishedAt') },
  { key: 'action', title: t('page.common.operation') },
])
</script>

<template>
  <component
    :is="embedded ? 'div' : AdminPage"
    class="min-w-0 max-w-full"
    v-bind="
      embedded
        ? {}
        : {
            title: t(
              mode === 'queue' ? 'page.moderation.queueTitle' : 'page.moderation.contentTitle',
            ),
            description: t(
              mode === 'queue' ? 'page.moderation.queueIntro' : 'page.moderation.contentIntro',
            ),
          }
    "
  >
    <div class="flex min-w-0 flex-col gap-3">
      <Alert
        v-if="lastResult"
        type="success"
        show-icon
        closable
        :message="lastResult"
        @close="lastResult = ''"
      />

      <ModerationFilters
        :campus="scope.campus"
        :kinds="categoryCounts?.kinds ?? []"
        :filters="filters"
        @update:filters="(value) => Object.assign(filters, value)"
        :mode="mode"
        :ready="scopeReady"
        :modules="availableModules"
        :locked="locked"
        @submit="search"
      />
      <Empty v-if="!scopeReady" :description="t('catalog.chooseSchool')" />
      <CategoryCounts
        v-if="scopeReady && queue"
        ref="categoryCounts"
        :scope="scope"
        :active="applied.category"
        :locked="locked"
        @pick="
          (value) => {
            filters.category = value
            search()
          }
        "
      />
      <div
        v-if="scopeReady"
        class="grid min-w-0 items-start gap-3"
        :class="splitPane && selected ? 'lg:grid-cols-[minmax(360px,460px)_minmax(0,1fr)]' : ''"
      >
        <div class="flex min-w-0 flex-col gap-3">
          <Card :bordered="false">
            <LoadState
              retain-rows
              :status="rows.error.value ? 'error' : rows.data.value ? 'ready' : 'loading'"
              :error="rows.error.value ? errorCode(rows.error.value) : ''"
              :empty="items.length === 0"
              :empty-text="t('page.moderation.empty')"
              @retry="refreshQueue"
            >
              <Table
                v-if="mode === 'queue'"
                :columns="taskColumns"
                :data-source="tasks"
                :pagination="false"
                row-key="id"
                size="middle"
                :scroll="{ x: 720 }"
                :row-selection="{
                  selectedRowKeys: chosen,
                  onChange: chooseRows,
                  getCheckboxProps: (row: Task) => ({
                    disabled: row.state !== 'waiting' || locked || row.content_kind === 'wiki_report' ||
                      (wikiSelection !== undefined && wikiSelection !== (row.module === 'wiki')),
                  }),
                }"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'kind'">
                    <code>{{ record.ticket_no }}</code>
                    <div>{{ t(`page.moderation.taskKind.${record.content_kind}`) }}</div>
                  </template>
                  <template v-else-if="column.key === 'category'">
                    {{
                      record.category
                        ? categoryLabel(record.category)
                        : t('page.moderation.uncategorized')
                    }}
                  </template>
                  <template v-else-if="column.key === 'reason'">
                    {{ !record.reason ? t('page.moderation.ruleReview') : record.reason }}
                  </template>
                  <template v-else-if="column.key === 'state'">
                    <Tag :color="stateColor(record.state)">
                      {{ t(`page.moderation.taskState.${record.state}`) }}
                    </Tag>
                  </template>
                  <template v-else-if="column.key === 'updated'">
                    {{ format.dateTime(record.updated_at) }}
                  </template>
                  <template v-else-if="column.key === 'action'">
                    <Button
                      type="link"
                      size="small"
                      :disabled="panelBusy || batchBusy"
                      @click="open(record.id)"
                    >
                      {{ t('page.common.open') }}
                    </Button>
                  </template>
                </template>
              </Table>
              <Table
                v-else
                :columns="entryColumns"
                :data-source="entries"
                :pagination="false"
                row-key="id"
                size="middle"
                :scroll="{ x: 720 }"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'title'">
                    {{ record.title || record.body.slice(0, 60) }}
                  </template>
                  <template v-else-if="column.key === 'kind'">
                    {{ t(`page.moderation.kind.${record.kind}`) }}
                  </template>
                  <template v-else-if="column.key === 'state'">
                    <Tag :color="stateColor(record.state)">{{
                      t(`page.moderation.state.${record.state}`)
                    }}</Tag><Tag v-if="record.featured" color="green">
                      {{ t('page.moderation.featured') }}
                    </Tag>
                  </template>
                  <template v-else-if="column.key === 'published'">
                    {{
                      record.published_at
                        ? format.dateTime(record.published_at)
                        : t('page.common.notProvided')
                    }}
                  </template>
                  <template v-else-if="column.key === 'action'">
                    <Button type="link" size="small" :disabled="panelBusy" @click="open(record.id)">
                      {{ t('page.common.open') }}
                    </Button>
                  </template>
                </template>
              </Table>
              <div class="mt-4 flex justify-center">
                <Button
                  v-if="rows.hasNextPage.value"
                  :loading="rows.isFetchingNextPage.value"
                  :disabled="locked"
                  @click="rows.fetchNextPage()"
                >
                  {{ t('page.common.loadMore') }}
                </Button>
              </div>
            </LoadState>
          </Card>
          <ModerationBatch
            :kinds="categoryCounts?.kinds ?? []"
            v-if="queue"
            v-model:chosen="chosen"
            :tasks="tasks"
            :scope="scope"
            :blocked="panelBusy || panelDirty"
            @pending="batchBusy = $event"
            @changed="afterBatch"
          />
        </div>
        <component
          v-if="selected"
          :is="splitPane ? Card : Drawer"
          class="min-w-0"
          v-bind="
            splitPane
              ? { bordered: false, 'data-testid': 'moderation-split-detail' }
              : { open: true, width: 'min(760px, 100vw)', maskClosable: false }
          "
          :title="t('page.moderation.detailTitle')"
          @close="close"
        >
          <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <Checkbox v-model:checked="autoNext">{{ t('page.moderation.autoNext') }}</Checkbox>
            <Space wrap>
              <Button size="small" :disabled="panelBusy || !neighbour(-1)" @click="move(-1)">{{
                t('page.moderation.previous')
              }}</Button>
              <Button size="small" :disabled="panelBusy || !neighbour(1)" @click="move(1)">{{
                t('page.moderation.next')
              }}</Button>
              <Button v-if="splitPane" size="small" @click="close">{{
                t('page.common.cancel')
              }}</Button>
            </Space>
          </div>
          <p class="mb-3 text-xs text-muted-foreground" data-testid="moderation-shortcut-hint">
            {{ t('page.moderation.shortcutsHint') }}
          </p>
          <DecisionPanel
            :kinds="categoryCounts?.kinds ?? []"
            ref="decisionPanel"
            :key="selected"
            :id="selected"
            :queue="queue"
            :blocked="batchBusy || !!chosen.length"
            @decided="decided"
            @pending="pending"
          />
        </component>
      </div>
    </div>
  </component>
</template>
