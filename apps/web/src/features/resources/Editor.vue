<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  useRuntime,
  useScopedMutation,
  isUncertainMutation,
  useScopedQuery,
  useFormat,
  errorCode,
  useErrorText,
  errorKey,
  jsonValue,
  type JsonValue,
} from '@stuhelper/vue-core'
import { useUploadSession } from '../../shared/composables/upload'
import { useLeaveGuard } from '../../shared/composables/leave'
import PageHeader from '../../shared/ui/PageHeader.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import TagInput from '../../shared/ui/TagInput.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { canEditResource, useAuthorResource } from './author'
import { useResourceOptions } from './api'
import type { Schema } from '../../shared/school'
const { t } = useI18n()
const { http, client, sessionEpoch } = useRuntime()
const route = useRoute(),
  router = useRouter()
const code = computed(() => String(route.params.code || ''))
const format = useFormat()
const initial = useAuthorResource(() => code.value)
const existing = initial.data
const blocked = computed(() => !!existing.value && !canEditResource(existing.value))
const context = computed(() => JSON.stringify([code.value, route.query.school, route.query.course_id, route.query.directory_id]))
const editor = ref<HTMLElement>()
const heading = ref<HTMLElement>()
const step = ref(1),
  tags = ref<string[]>([])
const emptyForm = (): Schema['Edit'] => ({
  title: '',
  description: '',
  category_id: '',
  course_id: String(route.query.course_id || ''),
  directory_id: String(route.query.directory_id || '') || undefined,
  origin_kind: 'original',
  access: 'public',
  attributes: {},
  media_asset_ids: [],
})
const form = reactive(emptyForm())
type Attachment = { name: string; id: string; sha256?: string; duplicate?: string; unchecked?: boolean }
const attachments = ref<Attachment[]>([])
const { school, meta, courses, selected, search, directories, label, choiceLabel, error, retry } =
  useResourceOptions(() => form.course_id)
const uploadLicense = computed(() =>
  form.origin_kind === 'original' ? meta.value?.upload_license : undefined,
)
const accepted = ref(false)
const needsLicense = computed(
  () => form.origin_kind === 'original' && (!uploadLicense.value || !accepted.value),
)
watch(
  [code, sessionEpoch, school, () => uploadLicense.value?.version, () => uploadLicense.value?.digest],
  () => {
    accepted.value = false
  },
  { flush: 'sync' },
)
const terms = useScopedQuery(
  'resource-terms',
  async (api) =>
    school.value
      ? ((
          await api().GET('/api/v1/schools/{school}/terms', {
            params: { path: { school: school.value } },
          })
        ).data ?? [])
      : [],
  () => school.value,
)
function resetAssociations() {
  form.directory_id = undefined
  form.teacher_id = undefined
}
const snapshot = () => JSON.stringify([form, tags.value, attachments.value])
let saved = snapshot()
const category = computed(() => meta.value?.categories.find((c) => c.id === form.category_id))
const initialized = ref(false)
const baseId = ref('')
const baseRevision = ref(0)
watch(
  [context, sessionEpoch],
  () => {
    cancel()
    busy.value = false
    search.value = ''
    save.reset()
    submitMutation.reset()
    pendingSubmit.value = undefined
    completing.value = false
    initialized.value = false
    baseId.value = ''
    baseRevision.value = 0
    step.value = 1
    for (const key of Object.keys(form)) Reflect.deleteProperty(form, key)
    Object.assign(form, emptyForm())
    tags.value = []
    attachments.value = []
    failure.value = ''
    progress.value = 0
    saved = snapshot()
  },
  { flush: 'sync' },
)
watch(
  [existing, context],
  ([r]) => {
    if (!r || !canEditResource(r) || r.short_code !== code.value || initialized.value) return
    initialized.value = true
    baseId.value = r.id
    baseRevision.value = r.revision
    const v = r.version
    Object.assign(form, {
      title: v.title,
      description: v.description,
      category_id: v.category_id,
      attributes: { ...v.attributes },
      origin_kind: v.origin_kind,
      access: v.access ?? r.access,
      origin_source: v.origin_source,
      origin_author: v.origin_author,
      origin_license: v.origin_license,
      course_id: r.course_id,
      directory_id: r.directory_id,
      teacher_id: r.teacher_id,
      term_id: r.term_id,
    })
    tags.value = v.tags?.slice() ?? []
    attachments.value = v.files.map((f) => ({ id: f.media_asset_id!, name: f.display_name, sha256: f.sha256 }))
    saved = snapshot()
  },
  { immediate: true },
)
const progress = ref(0),
  busy = ref(false),
  failure = ref('')
const { start, cancel, upload } = useUploadSession()
function pick(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  void add(files)
}
async function checkDuplicates(item: Attachment, signal: AbortSignal) {
  const duplicates = await http.api().GET('/api/v1/schools/{school}/resources/duplicates', {
    params: { path: { school: school.value }, query: { course_id: form.course_id, sha256: item.sha256! } },
    signal,
  })
  signal.throwIfAborted()
  item.duplicate = duplicates.data?.[0]?.short_code
  item.unchecked = false
}
async function retryCheck(item: Attachment) {
  if (locked.value || !item.unchecked) return
  const signal = start()
  busy.value = true
  failure.value = ''
  try { await checkDuplicates(item, signal) }
  catch (err) { if (!signal.aborted) failure.value = errorKey(err) }
  finally { busy.value = false }
}
async function add(files: File[]) {
  if (!files?.length || locked.value || !meta.value) return
  if (attachments.value.length + files.length > meta.value.max_files) {
    failure.value = 'error.invalid'
    return
  }
  busy.value = true
  failure.value = ''
  const signal = start()
  try {
    const total = Array.from(files).reduce((sum, file) => sum + file.size, 0)
    let bytes = 0
    progress.value = 0
    for (const file of Array.from(files)) {
      if (!file.size) {
        failure.value = 'resources.emptyFile'
        break
      }
      if (file.size > meta.value.max_bytes) {
        failure.value = 'error.payload_too_large'
        break
      }
      const digest =
        file.size <= 16 * 1024 * 1024
          ? Array.from(
              new Uint8Array(await crypto.subtle.digest('SHA-256', await file.arrayBuffer())),
              (x) => x.toString(16).padStart(2, '0'),
            ).join('')
          : undefined
      signal.throwIfAborted()
      const asset = await upload(
        school.value,
        file,
        {
          filename: file.name,
          purpose: 'resource_file',
          declared_size: file.size,
          reuse_existing: !!digest,
          expected_sha256: digest,
        },
        (n) => (progress.value = (bytes + n) / total),
      )
      signal.throwIfAborted()
      if (attachments.value.some((row) => row.id === asset.asset_id || (asset.sha256 && row.sha256 === asset.sha256))) {
        failure.value = 'resources.duplicateFile'
        continue
      }
      attachments.value.push({ id: asset.asset_id!, name: file.name, sha256: asset.sha256, unchecked: true })
      await checkDuplicates(attachments.value.at(-1)!, signal)
      bytes += file.size
      progress.value = bytes / total
    }
  } catch (e) {
    if (!signal.aborted) failure.value = errorKey(e)
  } finally {
    busy.value = false
  }
}
type Edit = Omit<Schema['Edit'], 'attributes'> & { attributes: Record<string, JsonValue> }
type Submission = { id: string; revision: number }
const pendingSubmit = ref<Submission>()
const save = useScopedMutation<{
  id: string
  revision: number
  school: string
  body: Edit
}, Submission>(async (http, input, key) => {
  const api = http.api()
  const header = { 'Idempotency-Key': key }
  const { data } = input.id
    ? await api.PUT('/api/v1/resources/{id}', {
        params: { path: { id: input.id }, header },
        body: { ...input.body, expected_revision: input.revision },
      })
    : await api.POST('/api/v1/schools/{school}/resources', {
        params: { path: { school: input.school }, header },
        body: input.body,
      })
  return { id: data!.id, revision: data!.revision }
})
const submitMutation = useScopedMutation<Submission>(async (http, { id, revision }, key) => {
  await http.api().POST('/api/v1/resources/{id}/submit', {
    params: { path: { id }, header: { 'Idempotency-Key': key } },
    body: { expected_revision: revision },
  })
})
const completing = ref(false)
const inFlight = computed(
  () =>
    busy.value ||
    (!!save.error.value && isUncertainMutation(save.error.value)) ||
    completing.value ||
    save.isPending.value ||
    submitMutation.isPending.value ||
    !!pendingSubmit.value,
)
const locked = computed(() => blocked.value || inFlight.value)
function refreshLicenseOnConflict(err: unknown) {
  if (uploadLicense.value && errorCode(err) === 'conflict') {
    accepted.value = false
    void client.invalidateQueries({ queryKey: ['resource-meta'] })
  }
}
async function complete(submission?: Submission) {
  const epoch = sessionEpoch.value
  const editing = context.value
  completing.value = true
  try {
    if (submission) {
      pendingSubmit.value = submission
      try {
        await submitMutation.mutateAsync(submission)
      } catch (err) {
        if (editing === context.value && epoch === sessionEpoch.value && !isUncertainMutation(err)) {
          pendingSubmit.value = undefined
          refreshLicenseOnConflict(err)
        }
        return
      }
      if (editing !== context.value || epoch !== sessionEpoch.value) return
      pendingSubmit.value = undefined
    }
    await Promise.all(
      ['my-resources', 'resources', 'resource', 'resource-edit'].map((name) =>
        client.invalidateQueries({ queryKey: [name] }),
      ),
    )
    if (editing !== context.value || epoch !== sessionEpoch.value) return
    saved = snapshot()
    leaving = true
    try {
      await router.push({ path: '/me/resources', query: { school: school.value } })
    } finally {
      leaving = false
    }
  } finally {
    if (editing === context.value && epoch === sessionEpoch.value) completing.value = false
  }
}
function retrySubmit() {
  if (pendingSubmit.value && !submitMutation.isPending.value) void complete(pendingSubmit.value)
}
let leaving = false
useLeaveGuard(
  () =>
    !leaving && !blocked.value && (inFlight.value || saved !== snapshot())
      ? t('common.leaveUnsaved')
      : '',
  { query: ['school', 'course_id', 'directory_id'] },
)
const lastSubmit = ref(false)
async function finish(submit: boolean, replay = false) {
  if ((!replay && locked.value) || save.isPending.value || blocked.value || needsLicense.value || attachments.value.some((row) => row.unchecked)) return
  lastSubmit.value = submit
  const license = uploadLicense.value
  const epoch = sessionEpoch.value
  const editing = context.value
  submitMutation.reset()
  const result = await save.mutateAsync(replay && save.variables.value ? save.variables.value : {
    id: baseId.value,
    revision: baseRevision.value,
    school: school.value,
    body: {
      ...form,
      upload_license_version: license?.version,
      upload_license_digest: license?.digest,
      directory_id: form.directory_id || undefined,
      attributes: Object.fromEntries(
        Object.entries(form.attributes ?? {})
          .filter(([, value]) => value != null && value !== '')
          .map(([key, value]) => [key, jsonValue(value)]),
      ),
      tags: tags.value.slice(),
      teacher_id: form.teacher_id || undefined,
      term_id: form.term_id || undefined,
      media_asset_ids: attachments.value.map((f) => f.id),
    },
  }).catch((err) => {
    if (editing === context.value && epoch === sessionEpoch.value) refreshLicenseOnConflict(err)
    return undefined
  })
  if (!result || editing !== context.value || epoch !== sessionEpoch.value) return
  baseId.value = result.id
  baseRevision.value = result.revision
  // A saved draft is visible in the owner's list even if submission fails.
  void client.invalidateQueries({ queryKey: ['my-resources'], refetchType: 'none' })
  saved = snapshot()
  await complete(submit ? result : undefined)
}
const errorText = useErrorText()
const loadingFailure = computed(() => {
  if (errorCode(terms.error.value) === 'eligibility_required') return terms.error.value
  return error.value || terms.error.value
})
function focusStep(el?: HTMLElement | null) {
  if (!el) return
  el.focus({ preventScroll: true })
  el.scrollIntoView?.({ block: 'start' })
}
watch(step, () => focusStep(heading.value ?? editor.value?.querySelector('input')), { flush: 'post' })
watch([save.error, submitMutation.error, failure], () => {
  const alert = editor.value?.querySelector<HTMLElement>('[role="alert"]')
  if (alert) { alert.tabIndex = -1; focusStep(alert) }
}, { flush: 'post' })
</script>
<template>
  <div ref="editor" class="resources appear">
    <PageHeader
      :title="t(code ? 'resources.edit' : 'resources.new')"
      :back="router.resolve({ path: '/resources', query: { school: school || undefined } }).fullPath"
      :back-label="t('resources.title')"
    >
      <template #actions>{{ step }} / 2</template>
    </PageHeader>
    <ErrorNotice v-if="loadingFailure" :code="errorCode(loadingFailure)"
      @retry="loadingFailure === terms.error.value ? terms.refetch() : retry()" />
    <ErrorNotice v-if="save.error.value" :code="errorCode(save.error.value)"
      :retryable="isUncertainMutation(save.error.value)" @retry="finish(lastSubmit, true)" />
    <ErrorNotice
      v-if="submitMutation.error.value"
      :code="errorCode(submitMutation.error.value)"
      :retryable="!!pendingSubmit"
      @retry="retrySubmit"
    />
    <AsyncState
      :status="initial.error.value ? 'error' : initial.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(initial.error.value)"
      :empty="!!code && !existing"
      @retry="initial.refetch()"
    >
      <div v-if="blocked" class="notice notice-warning" role="status">
        {{ existing?.version.state === 'pending' ? t('resources.pendingEditHint') : t('error.conflict') }}
        <RouterLink :to="{ path: '/me/resources', query: { school: existing?.school } }" class="btn">{{ t('resources.mine') }}</RouterLink>
      </div>
      <p v-else-if="meta && !meta.categories.length" class="notice notice-warning" role="status">{{ t('resources.noCategories') }}</p>
      <form v-else-if="step === 1 && (!code || existing)" class="card stack" @submit.prevent="step = 2">
        <label class="field"
          >{{ t('resources.name')
          }}<input
            class="input"
            v-model="form.title"
            required
            maxlength="200"
            name="resource-title"
        /></label>
        <div class="columns">
          <label class="field"
            >{{ t('academic.course')
            }}<AppSelect
              class="select"
              v-model="form.course_id"
              name="resource-course"
              remote
              :selected-label="selected?.name"
              @search="search = $event"
              required
              :disabled="existing?.state === 'published'"
              @change="resetAssociations"
            >
              <option value="" disabled>{{ t('common.choose') }}</option>
              <option v-for="c in courses" :key="c.id" :value="c.id">{{ c.name }}</option>
            </AppSelect></label
          >
          <label v-if="form.course_id" class="field"
            >{{ t('resources.directory')
            }}<AppSelect
              class="select"
              v-model="form.directory_id"
              name="resource-directory"
              :disabled="existing?.state === 'published'"
            >
              <option value="">{{ t('common.notSpecified') }}</option>
              <option v-for="d in directories" :key="d.id" :value="d.id">
                {{ d.label }}
              </option>
            </AppSelect></label
          >
          <label v-if="form.course_id" class="field"
            >{{ t('academic.feed.teacher') }}
            <AppSelect
              v-model="form.teacher_id"
              name="resource-teacher"
              class="select"
              :disabled="existing?.state === 'published'"
            >
              <option value="">{{ t('common.notSpecified') }}</option>
              <option v-for="teacher in selected?.teachers" :key="teacher.id" :value="teacher.id">
                {{ teacher.name }}
              </option>
            </AppSelect>
          </label>
          <label class="field"
            >{{ t('academic.feed.term') }}
            <AppSelect
              v-model="form.term_id"
              name="resource-term"
              class="select"
              :disabled="existing?.state === 'published'"
            >
              <option value="">{{ t('common.notSpecified') }}</option>
              <option v-for="term in terms.data.value" :key="term.id" :value="term.id">
                {{ term.name }}
              </option>
            </AppSelect>
          </label>
        </div>
        <label class="field"
          >{{ t('resources.category')
          }}<AppSelect
            class="select"
            v-model="form.category_id"
            name="resource-category"
            required
            @change="form.attributes = {}"
          >
            <option value="" disabled>{{ t('common.choose') }}</option>
            <option v-for="c in meta?.categories" :key="c.id" :value="c.id">
              {{ label(c.names) }}
            </option>
          </AppSelect></label
        >
        <label v-for="f in category?.fields_schema" :key="f.key" class="field"
          >{{ label(f.names) }}
          <AppSelect
            class="select"
            v-if="f.type === 'choice'"
            :model-value="String(form.attributes![f.key] ?? '')"
            @update:model-value="form.attributes![f.key] = $event"
          >
            <option value="">{{ t('common.choose') }}</option>
            <option v-for="v in f.choices" :key="v" :value="v">{{ choiceLabel(v) }}</option>
          </AppSelect>
          <input
            class="input"
            v-else
            v-model="form.attributes![f.key]"
            :type="f.type === 'integer' ? 'number' : 'text'"
          />
        </label>
        <label class="field"
          >{{ t('resources.description')
          }}<textarea class="textarea" v-model="form.description" rows="4" maxlength="5000" />
        </label>
        <label class="field">
          {{ t('resources.access') }}
          <AppSelect v-model="form.access" class="select" name="resource-access">
            <option value="public">{{ t('resources.public') }}</option>
            <option value="restricted">{{ t('resources.restricted') }}</option>
          </AppSelect>
        </label>
        <TagInput v-model="tags" :label="t('resources.tags')" />
        <label class="field"
          >{{ t('resources.origin')
          }}<AppSelect class="select" v-model="form.origin_kind">
            <option v-for="v in ['original', 'known', 'unknown']" :key="v" :value="v">
              {{ t('resources.' + v) }}
            </option>
          </AppSelect></label
        >
        <label v-if="form.origin_kind === 'known'" class="field"
          >{{ t('resources.source') }}<input class="input" v-model="form.origin_source" required
        /></label>
        <label class="field"
          >{{ t('resources.author') }}<input class="input" v-model="form.origin_author"
        /></label>
        <label class="field"
          >{{ t('resources.license') }}<input class="input" v-model="form.origin_license"
        /></label>
        <p v-if="meta && form.origin_kind === 'original' && !uploadLicense" role="alert">
          {{ t('resources.uploadLicenseUnavailable') }}
        </p>
        <button
          class="btn btn-primary"
          :disabled="!meta?.upload_enabled || (form.origin_kind === 'original' && !uploadLicense)"
        >
          {{ t('common.next') }}
        </button>
      </form>
      <section v-else-if="step === 2" class="card stack">
        <h2 ref="heading" tabindex="-1">{{ t('resources.files') }} · {{ attachments.length }} / {{ meta?.max_files }}</h2>
        <label class="drop stack" @dragover.prevent @drop.prevent="add(Array.from($event.dataTransfer?.files ?? []))"
          >{{ t('resources.drop') }} · {{ format.bytes(meta?.max_bytes ?? 0) }}
          <input
            type="file"
            multiple
            :disabled="locked"
            @change="pick"
        /></label>
        <progress v-if="busy" :value="progress" /><button v-if="busy" class="btn" @click="cancel">
          {{ t('common.cancel') }}
        </button>
        <p v-if="failure" role="alert">{{ failure.startsWith('resources.') ? t(failure) : errorText(failure) }}</p>
        <div v-for="(f, i) in attachments" :key="f.id" class="line split file">
          {{ f.name }}
          <button v-if="f.unchecked" class="btn" :disabled="locked" @click="retryCheck(f)">{{ t('common.retry') }}</button>
          <RouterLink v-if="f.duplicate" :to="'/resources/' + f.duplicate" target="_blank">{{
            t('resources.duplicate')
          }}</RouterLink><button class="btn" :disabled="locked" @click="attachments.splice(i, 1)">
            {{ t('resources.delete') }}
          </button>
        </div>
        <div v-if="uploadLicense" class="line">
          <label class="check">
            <input v-model="accepted" name="upload-license" type="checkbox" :disabled="locked" />
            {{ t('consent.agree', { name: t('resources.uploadLicense') }) }}
            {{ t('consent.version', { version: uploadLicense.version }) }}
          </label>
          <RouterLink
            :to="`/legal/${uploadLicense.slug}/versions/${encodeURIComponent(uploadLicense.version)}`"
            target="_blank"
            rel="noopener"
          >{{ t('legal.readFull') }}</RouterLink>
        </div>
        <p v-else-if="form.origin_kind === 'original'" role="alert">
          {{ t('resources.uploadLicenseUnavailable') }}
        </p>
        <div class="line">
          <button class="btn" :disabled="locked" @click="step = 1">{{ t('common.back') }}</button>
          <button
            v-for="submit in [false, true]"
            :key="String(submit)"
            class="btn"
            :class="{ 'btn-primary': submit }"
            :disabled="locked || !attachments.length || needsLicense || attachments.some(row => row.unchecked)"
            @click="finish(submit)"
          >
            {{ t(submit ? 'common.submit' : 'resources.draft') }}
          </button>
        </div>
      </section>
    </AsyncState>
  </div>
</template>
