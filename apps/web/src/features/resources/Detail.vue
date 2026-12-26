<script setup lang="ts">
import QuickModeration from '../moderation/QuickModeration.vue'
import { useVisibleContent } from '../../shared/composables/visibleContent'
import FavoriteButton from '../favorites/FavoriteButton.vue'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  useScopedMutation,
  useScopedQuery,
  useFormat,
  useRuntime,
  errorCode,
} from '@stuhelper/vue-core'
import type { paths } from '@stuhelper/client-core'
import type { Schema } from '../../shared/school'
import { violationCategories } from '../moderation/categories'
import AsyncState from '../../shared/ui/AsyncState.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import Preview from './Preview.vue'
import { download } from './api'
import './resources.css'
const route = useRoute(),
  { t } = useI18n()
const format = useFormat()
const code = computed(() => String(route.params.code))
const detail = useScopedQuery(
  'resource',
  async (api) =>
    (
      await api().GET('/api/v1/resources/{short_code}', {
        params: { path: { short_code: code.value } },
      })
    ).data!,
  () => code.value,
  { refetchOnWindowFocus: true },
)
const { error, refetch } = detail
const r = useVisibleContent(detail)
function refresh() {
  void refetch()
}
const index = ref(0)
watch(code, () => (index.value = 0))
const file = computed(() => r.value?.version.files[index.value])
const previewPath = '/api/v1/resources/{short_code}/files/{file_id}/preview' satisfies keyof paths
const downloadPath = '/api/v1/resources/{short_code}/files/{file_id}/download' satisfies keyof paths
function fileURL(path: typeof previewPath | typeof downloadPath) {
  return path.replace('{short_code}', encodeURIComponent(code.value))
    .replace('{file_id}', encodeURIComponent(file.value?.id ?? ''))
}
const { sessionEpoch, principal } = useRuntime()
const locked = computed(() => {
  const grant = r.value?.entitlement
  return grant?.unlocked === false && !grant.covered_by_plan
})
// Keep the denial outside Preview across a cache purge. A transient absence
// of detail data is not a change of selection or access.
const deniedPreview = ref<string>()
const previewKey = computed(() => {
  const resource = r.value
  if (!resource || !file.value) return
  const grant = resource.entitlement
  return [
    sessionEpoch.value,
    principal.value?.id,
    resource.id,
    resource.version.id,
    file.value.id,
    resource.access,
    grant?.unlocked,
    grant?.covered_by_plan,
  ].join(':')
})
watch(previewKey, (key) => {
  if (key && key !== deniedPreview.value) deniedPreview.value = undefined
})
function retryPreview() {
  if (locked.value) refresh()
  else deniedPreview.value = undefined
}
const downloadFile = useScopedMutation<{ code: string; fileId: string }>(
  async (http, target) => {
    const signal = http.binarySignal
    const { data } = await http
      .api()
      .POST('/api/v1/resources/{short_code}/files/{file_id}/download-ticket', {
        params: { path: { short_code: target.code, file_id: target.fileId } },
      })
    signal.throwIfAborted()
    if (data?.download_path) download(data.download_path)
  },
)
function onDownloadClick(event: MouseEvent) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
  event.preventDefault()
  if (!file.value || downloadFile.isPending.value) return
  downloadFile.mutate({ code: code.value, fileId: file.value.id })
}
const receipt = ref('')
watch([code, sessionEpoch], () => { receipt.value = '' })
const dialog = ref(false),
  reason = ref(''),
  category = ref('spam'),
  kind = ref<Schema['RequestBody']['kind']>('report')
const send = useScopedMutation<Schema['RequestBody']>(async (http, body, key) => {
  const signal = http.binarySignal
  const target = code.value
  const { data } = await http.api().POST('/api/v1/resources/{id}/requests', {
    params: { path: { id: r.value!.id }, header: { 'Idempotency-Key': key } },
    body,
  })
  signal.throwIfAborted()
  if (target !== code.value) return
  receipt.value = data?.task_id ?? ''
  dialog.value = false
  reason.value = ''
  await refetch()
})
</script>
<template>
  <div class="resources appear">
    <p v-if="receipt" class="notice notice-success" role="status">{{ t('resources.receipt') }} <bdi>{{ receipt }}</bdi></p>
    <AsyncState
      :status="error ? 'error' : r ? 'ready' : 'loading'"
      :error="errorCode(error)"
      skeleton="detail"
      @retry="refresh"
    >
      <template v-if="r">
        <PageHeader :title="r.version.title" back="/resources" :back-label="t('resources.title')">
          <template #actions>
            <FavoriteButton kind="resource" :id="r.id" />
            <QuickModeration module="resources" :target="r" />
          </template>
          <div class="muted">
            {{ r.course_name }} · <bdi>{{ r.uploader ?? t('common.unknown') }}</bdi> ·
            {{ r.version.tags?.join(' · ') }}
          </div>
        </PageHeader>
        <p>{{ r.version.description }}</p>
        <p class="muted">
          {{
            [
              t('resources.' + r.version.origin_kind),
              r.version.origin_source,
              r.version.origin_author,
              r.version.origin_license,
            ]
              .filter(Boolean)
              .join(' · ')
          }}
        </p>
        <section class="card stack">
          <div class="line">
            <button
              v-for="(f, i) in r.version.files"
              :key="f.id"
              class="btn"
              :class="{ chosen: i === index }"
              @click="index = i"
            >
              {{ f.display_name }}
            </button>
          </div>
          <template v-if="file"
            ><div class="line split">
              <small>{{ file.mime_type }} · {{ format.bytes(file.size_bytes) }}</small
              ><a
                class="btn btn-primary"
                :href="fileURL(downloadPath)"
                download
                :aria-busy="downloadFile.isPending.value || undefined"
                @click="onDownloadClick"
                >{{ t('resources.download') }}</a
              >
            </div>
            <ErrorNotice
              v-if="downloadFile.error.value"
              :code="errorCode(downloadFile.error.value)"
              :retryable="false"
            />
            <ErrorNotice
              v-if="locked || deniedPreview === previewKey"
              :code="locked ? 'entitlement_required' : 'forbidden'"
              @retry="retryPreview"
            />
            <Preview
              v-else
              :key="previewKey"
              :file="file"
              :url="fileURL(previewPath)"
              @forbidden="deniedPreview = previewKey"
            />
          </template>
        </section>
        <div class="line">
          <button
            class="btn"
            @click="
              () => {
                kind = r?.mine ? 'delete_request' : 'report'
                send.reset()
                dialog = true
              }
            "
          >
            {{ t(r.mine ? 'resources.delete_request' : 'resources.report') }}
          </button>
          <RouterLink
            v-if="r.mine"
            class="btn"
            :to="{ path: '/resources/' + code + '/edit', query: { school: r.school } }"
            >{{ t('resources.edit') }}</RouterLink
          >
          <span v-if="send.isSuccess.value">{{ t('resources.sent') }}</span>
        </div>
        <SheetDialog
          :open="dialog"
          :title="t('resources.' + kind)"
          @close="!send.isPending.value && (dialog = false)"
        >
          <form
            class="stack"
            @submit.prevent="
              send.mutate({ kind, reason, category: kind === 'report' ? category : undefined })
            "
          >
            <AppSelect
              class="select"
              v-if="kind === 'report'"
              v-model="category"
              :aria-label="t('resources.category')"
            >
              <option v-for="v in violationCategories" :key="v" :value="v">
                {{ t('violation.categories.' + v + '.name') }}
              </option>
            </AppSelect>
            <label class="field"
              >{{ t('resources.reason')
              }}<textarea class="textarea" v-model="reason" required maxlength="500" />
            </label>
            <ErrorNotice
              v-if="send.error.value"
              :code="errorCode(send.error.value)"
              :retryable="false"
            />
            <div class="form-actions">
              <button
                class="btn"
                type="button"
                :disabled="send.isPending.value"
                @click="dialog = false"
              >
                {{ t('common.cancel') }}</button><button
                class="btn btn-primary"
                :disabled="!reason.trim() || send.isPending.value"
              >
                {{ t('common.submit') }}
              </button>
            </div>
          </form>
        </SheetDialog>
      </template>
    </AsyncState>
  </div>
</template>
