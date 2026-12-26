<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Drawer,
  Input,
  Select,
  Space,
  Table,
  Tabs,
  TabPane,
  Tag,
} from 'ant-design-vue'
import {
  useRuntime,
  useDebouncedValue,
  errorCode,
  useErrorText,
  useFormat,
} from '@stuhelper/vue-core'
import { covers, useFilter } from '../../shared/scope'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import AuthorReveal from '../../shared/ui/AuthorReveal.vue'
import AttachmentPreviewModal from '../../shared/ui/AttachmentPreviewModal.vue'
import { stateColor } from '../../shared/ui/state-color'
import { useEntries, useModerate, type Entry, type Action } from './api'
const { t } = useI18n(),
  format = useFormat()
const { principal, sessionEpoch } = useRuntime()
const selection = useFilter('community')
const tab = ref('posts'),
  state = ref(''),
  q = ref(''),
  reason = ref('')
const zones = ['square', 'mutual_aid'] as const
const channels = ['course', 'resource', 'campus', 'market', 'team', 'errand', 'agency'] as const
const zone = ref<(typeof zones)[number]>(),
  channel = ref<(typeof channels)[number]>()
const campusLocked = computed(() => selection.value.campus !== '*')
const campus = ref('')
watch(
  [() => selection.value.school, () => selection.value.campus],
  ([, c]) => {
    campus.value = c === '*' ? '' : c
  },
  { immediate: true, flush: 'sync' },
)
const resetOn = () => [
  selection.value.school,
  selection.value.campus,
  tab.value,
  state.value,
  zone.value,
  channel.value,
]
const searchQuery = useDebouncedValue(() => q.value, { resetOn })
const searchCampus = useDebouncedValue(() => campus.value.trim(), { resetOn })
const query = computed(() => ({
  school: selection.value.school === '*' ? undefined : selection.value.school,
  campus: campusLocked.value ? selection.value.campus : searchCampus.value || undefined,
  state: state.value || undefined,
  q: searchQuery.value || undefined,
  zone: zone.value,
  channel: channel.value,
}))
const pages = useEntries(
  () => tab.value === 'comments',
  () => query.value,
)
const rows = computed(
  () =>
    pages.data.value?.pages
      .flatMap((p) => p.items)
      .filter((r): r is Entry => 'title' in r || 'post_id' in r) ?? [],
)
const item = ref<Entry>()
const attachment = ref<{ name: string; url: string }>()
const revealing = ref(false)
const moderate = useModerate()
const revealPath = computed(() => {
  const r = item.value
  if (!r?.anonymous) return undefined
  const scope = { school: r.school, campus: r.campus || '*', module: 'community', group_id: '*' }
  if (
    principal.value?.is_super_admin ||
    principal.value?.grants.some(
      (g) => g.permission === 'community.author.read' && covers(g, scope),
    )
  )
    return (
      '/api/v1/admin/community/' +
      ('post_id' in r ? 'comments' : 'posts') +
      '/' +
      r.id +
      '/author-reveal'
    )
  return undefined
})
watch(revealPath, () => (revealing.value = false), { flush: 'sync' })
watch([tab, () => JSON.stringify(query.value), sessionEpoch], () => (item.value = undefined), {
  flush: 'sync',
})
watch(
  item,
  () => {
    attachment.value = undefined
    revealing.value = false
    reason.value = ''
    moderate.reset()
  },
  { flush: 'sync' },
)
const actions = computed(() => {
  const r = item.value
  const available: Action[] = []
  if (!r || r.state === 'withdrawn') return available
  if (r.state === 'published' || r.state === 'pending') available.push('hide')
  if (r.state !== 'removed') available.push('remove')
  if (r.state === 'hidden' || r.state === 'removed') available.push('restore')
  if ('pinned' in r) available.push(r.pinned ? 'unpin' : 'pin', r.locked ? 'unlock' : 'lock')
  return available
})
function submit(action: Action) {
  const r = item.value
  if (!r || moderate.isPending.value) return
  moderate.mutate(
    {
      id: r.id,
      comment: 'post_id' in r,
      body: { action, reason: reason.value.trim(), expected_revision: r.revision },
    },
    {
      onSuccess: () => {
        item.value = undefined
      },
    },
  )
}
const columns = computed(() => [
  { key: 'title', title: t('community.' + tab.value) },
  { dataIndex: 'school', title: t('scope.school') },
  { dataIndex: 'campus', title: t('scope.campus') },
  { key: 'state', title: t('page.common.status') },
  { key: 'actions', title: t('page.common.operation') },
])
const states = ['published', 'pending', 'hidden', 'removed', 'withdrawn']
const errorText = useErrorText()
</script>
<template>
  <AdminPage :title="t('community.title')">
    <Tabs v-model:active-key="tab"
      ><TabPane v-for="v in ['posts', 'comments']" :key="v" :tab="t('community.' + v)"
    /></Tabs>
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <Input
        v-model:value="q"
        class="sm:w-56!"
        allow-clear
        :maxlength="150"
        :placeholder="t('page.common.search')"
      />
      <Input
        v-model:value="campus"
        class="sm:w-44!"
        :disabled="campusLocked"
        :allow-clear="!campusLocked"
        :placeholder="t('scope.campus')"
      />
      <Select
        v-model:value="state"
        class="min-w-36"
        :options="
          ['', ...states].map((value) => ({
            value,
            label: value ? t('page.moderation.state.' + value) : t('page.common.all'),
          }))
        "
      />
      <Select
        v-model:value="zone"
        allow-clear
        class="min-w-36"
        :placeholder="t('community.zone')"
        :options="zones.map((value) => ({ value, label: t('community.' + value) }))"
      />
      <Select
        v-model:value="channel"
        allow-clear
        class="min-w-36"
        :placeholder="t('community.channel')"
        :options="channels.map((value) => ({ value, label: t('community.' + value) }))"
      />
    </div>
    <LoadState
      :status="pages.error.value ? 'error' : pages.data.value ? 'ready' : 'loading'"
      :error="errorCode(pages.error.value)"
      :empty="!rows.length"
      retain-rows
      @retry="pages.refetch()"
    >
      <Table
        :columns="columns"
        :data-source="rows"
        row-key="id"
        :pagination="false"
        size="middle"
        :scroll="{ x: 760 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'title'"
            ><span class="break-words">{{ record.title || record.body.slice(0, 120) }}</span> ·
            <code>{{ record.short_code }}</code>
            <Tag v-if="record.unavailable_reason" color="warning">{{
              t('community.unavailable')
            }}</Tag>
            <Tag v-if="record.pinned">{{ t('community.pinned') }}</Tag><Tag v-if="record.locked">{{
              t('community.locked')
            }}</Tag>
          </template>
          <Tag v-else-if="column.key === 'state'" :color="stateColor(record.state)">{{
            t('page.moderation.state.' + record.state)
          }}</Tag>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="item = record as Entry"
            >{{ t('community.manage') }}</Button
          >
        </template>
      </Table>
      <Button
        v-if="pages.hasNextPage.value"
        class="mt-3"
        :loading="pages.isFetchingNextPage.value"
        @click="pages.fetchNextPage()"
        >{{ t('page.common.loadMore') }}</Button
      >
    </LoadState>
    <Drawer :open="!!item" :title="item?.short_code" :width="480" @close="item = undefined">
      <div v-if="item" class="grid gap-4 break-words">
        <template v-if="'title' in item"
          ><strong>{{ item.title }}</strong>
          <p>
            {{
              [t('community.' + item.zone), t('community.' + item.channel), ...item.tags]
                .filter((part) => part.trim())
                .join(' · ')
            }}
          </p>
          <Tag v-if="item.unavailable_reason" color="warning">{{ t('community.unavailable') }}</Tag>
          <dl v-if="item.mutual_aid" class="grid grid-cols-[auto_1fr] gap-2">
            <template v-if="item.mutual_aid.status">
              <dt>{{ t('community.mutual_aid') }}</dt>
              <dd>{{ t('community.' + item.mutual_aid.status) }}</dd>
            </template>
            <template v-for="key in ['location', 'time_hint', 'contact_hint'] as const" :key="key">
              <template v-if="item.mutual_aid[key]">
                <dt>{{ t('page.moderation.fields.community.' + key) }}</dt>
                <dd>{{ item.mutual_aid[key] }}</dd>
              </template>
            </template>
          </dl>
        </template>
        <p class="whitespace-pre-wrap">{{ item.body }}</p>
        <bdi>{{
          item.anonymous
            ? t('page.moderation.anonymous') + ' · ' + item.anonymous_label
            : item.author?.display_name
        }}</bdi>
        <template v-if="'images' in item"
          ><Button
            v-for="(image, i) in item.images"
            :key="image.media_asset_id"
            @click="
              attachment = {
                url:
                  '/api/v1/admin/community/managed/' +
                  item.id +
                  '/images/' +
                  image.media_asset_id +
                  '/preview',
                name: t('resources.preview') + ' ' + (i + 1),
              }
            "
            >{{ t('resources.preview') }} {{ i + 1 }} · {{ format.bytes(image.size_bytes) }}</Button
          ></template
        >
        <Button v-if="revealPath" @click="revealing = true">{{
          t('page.moderation.reveal')
        }}</Button>
        <ReasonInput v-if="actions.length" v-model="reason" />
        <Space wrap
          ><Button
            v-for="action in actions"
            :key="action"
            :disabled="!principal?.is_super_admin && !reason.trim()"
            :loading="moderate.isPending.value"
            @click="submit(action)"
            >{{ t('page.moderation.actions.' + action) }}</Button
          ></Space
        >
        <Alert
          v-if="moderate.error.value"
          type="error"
          :message="errorText(moderate.error.value)"
        />
      </div>
    </Drawer>
    <AttachmentPreviewModal v-if="attachment" v-bind="attachment" @close="attachment = undefined" />
    <AuthorReveal v-if="revealing && revealPath" :path="revealPath" @close="revealing = false" />
  </AdminPage>
</template>
