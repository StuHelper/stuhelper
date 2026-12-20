<script setup lang="ts">
import { computed, reactive, ref, watch, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useRuntime, useScopedMutation, errorKey } from '@stuhelper/vue-core'
import { mine, useResourceOptions } from './api'
import type { Schema } from '../academic/api'
const { t } = useI18n()
const { http, sessionEpoch } = useRuntime()
const route = useRoute(),
  router = useRouter()
const code = String(route.params.code || '')
const { school, meta, courses, directories, label, error } = useResourceOptions()
const initial = mine(() => code || undefined)
const existing = computed(() => (code ? initial.data.value?.[0] : undefined))
const step = ref(1),
  tags = ref('')
const form = reactive<Schema['Edit']>({
  title: '',
  description: '',
  category_id: '',
  course_id: String(route.query.course_id || ''),
  directory_id: String(route.query.directory_id || '') || undefined,
  origin_kind: 'original',
  attributes: {},
  media_asset_ids: [],
})
const attachments = ref<{ name: string; id: string; duplicate?: string }[]>([])
const category = computed(() => meta.value?.categories.find((c) => c.id === form.category_id))
const initialized = ref(false)
watch(
  existing,
  (r) => {
    if (!r || initialized.value) return
    initialized.value = true
    const v = r.version
    Object.assign(form, {
      title: v.title,
      description: v.description,
      category_id: v.category_id,
      attributes: { ...v.attributes },
      origin_kind: v.origin_kind,
      origin_source: v.origin_source,
      origin_author: v.origin_author,
      origin_license: v.origin_license,
      course_id: r.course_id,
      directory_id: r.directory_id,
      teacher_id: r.teacher_id,
      term_id: r.term_id,
    })
    tags.value = v.tags?.join(', ') ?? ''
    attachments.value = v.files.map((f) => ({ id: f.media_asset_id!, name: f.display_name }))
  },
  { immediate: true },
)
const progress = ref(0),
  busy = ref(false),
  failure = ref('')
let controller: AbortController | undefined
const createUpload = useScopedMutation<
  { school: string; body: Schema['CreateUploadBody'] },
  Schema['Upload']
>(async (http, { school, body }, key) => {
  const signal = controller!.signal
  signal.throwIfAborted()
  const { data } = await http.api().POST('/api/v1/media/uploads', {
    params: { query: { school }, header: { 'Idempotency-Key': key } },
    body,
    signal,
  })
  signal.throwIfAborted()
  return data!
})
function cancel() {
  controller?.abort()
}
watch(sessionEpoch, cancel)
onBeforeUnmount(cancel)
async function add(files: FileList | null | undefined) {
  if (!files?.length || busy.value || !meta.value) return
  if (attachments.value.length + files.length > meta.value.max_files) {
    failure.value = 'error.invalid'
    return
  }
  busy.value = true
  failure.value = ''
  controller = new AbortController()
  const { signal } = controller
  try {
    const total = Array.from(files).reduce((sum, file) => sum + file.size, 0)
    let bytes = 0
    progress.value = 0
    for (const file of Array.from(files)) {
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
      const data = await createUpload.mutateAsync({
        school: school.value,
        body: {
          filename: file.name,
          purpose: 'resource_file',
          declared_size: file.size,
          reuse_existing: !!digest,
          expected_sha256: digest,
        },
      })
      const upload = data.asset_id
        ? data
        : await http.upload({
            id: data.id,
            file,
            offset: data.uploaded_bytes,
            signal,
            progress: (n) => (progress.value = (bytes + n) / total),
          })
      signal.throwIfAborted()
      const duplicates = await http.api().GET('/api/v1/schools/{school}/resources/duplicates', {
        params: {
          path: { school: school.value },
          query: { course_id: form.course_id, sha256: upload.sha256! },
        },
        signal,
      })
      signal.throwIfAborted()
      attachments.value.push({
        id: upload.asset_id!,
        name: file.name,
        duplicate: duplicates.data?.[0]?.short_code,
      })
      bytes += file.size
      progress.value = bytes / total
    }
  } catch (e) {
    if (!signal.aborted) failure.value = errorKey(e)
  } finally {
    busy.value = false
  }
}
const save = useScopedMutation<{ body: Schema['Edit']; submit: boolean }>(
  async (http, input, key) => {
    const api = http.api()
    const header = { 'Idempotency-Key': key }
    const r = existing.value
    const { data } = r
      ? await api.PUT('/api/v1/resources/{id}', {
          params: { path: { id: r.id }, header },
          body: { ...input.body, expected_revision: r.revision },
        })
      : await api.POST('/api/v1/schools/{school}/resources', {
          params: { path: { school: school.value }, header },
          body: input.body,
        })
    if (input.submit)
      await api.POST('/api/v1/resources/{id}/submit', {
        params: { path: { id: data!.id }, header: { 'Idempotency-Key': key + '-submit' } },
        body: { expected_revision: data!.revision },
      })
    await router.push('/me/resources')
  },
)
function finish(submit: boolean) {
  save.mutate({
    submit,
    body: {
      ...form,
      directory_id: form.directory_id || undefined,
      attributes: Object.fromEntries(
        Object.entries(form.attributes ?? {}).filter(([, value]) => value != null && value !== ''),
      ),
      tags: tags.value
        .split(',')
        .map((t) => t.trim())
        .filter(Boolean),
      media_asset_ids: attachments.value.map((f) => f.id),
    },
  })
}
</script>
<template>
  <div class="resources appear">
    <header class="line split">
      <h1>{{ t(code ? 'resources.edit' : 'resources.new') }}</h1>
      <span>{{ step }} / 2</span>
    </header>
    <p v-if="error || save.error.value || initial.error.value" role="alert">
      {{ t(errorKey(error || save.error.value || initial.error.value)) }}
    </p>
    <form v-if="step === 1 && (!code || existing)" class="card stack" @submit.prevent="step = 2">
      <label class="field"
        >{{ t('resources.name')
        }}<input v-model="form.title" required maxlength="200" name="resource-title"
      /></label>
      <div class="columns">
        <label class="field"
          >{{ t('academic.course')
          }}<select
            v-model="form.course_id"
            name="resource-course"
            required
            :disabled="existing?.state === 'published'"
            @change="form.directory_id = undefined"
          >
            <option value="" disabled>{{ t('common.choose') }}</option>
            <option v-for="c in courses" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select></label
        >
        <label class="field"
          >{{ t('resources.directory')
          }}<select
            v-model="form.directory_id"
            name="resource-directory"
            :disabled="existing?.state === 'published'"
          >
            <option :value="undefined">{{ t('common.notSpecified') }}</option>
            <option v-for="d in directories(form.course_id)" :key="d.id" :value="d.id">
              {{ d.label }}
            </option>
          </select></label
        >
      </div>
      <label class="field"
        >{{ t('resources.category')
        }}<select
          v-model="form.category_id"
          name="resource-category"
          required
          @change="form.attributes = {}"
        >
          <option value="" disabled>{{ t('common.choose') }}</option>
          <option v-for="c in meta?.categories" :key="c.id" :value="c.id">
            {{ label(c.names) }}
          </option>
        </select></label
      >
      <label v-for="f in category?.fields_schema" :key="f.key" class="field"
        >{{ label(f.names) }}
        <select v-if="f.type === 'choice'" v-model="form.attributes![f.key]">
          <option :value="undefined">{{ t('common.choose') }}</option>
          <option v-for="v in f.choices" :key="v">{{ v }}</option>
        </select>
        <input
          v-else
          v-model="form.attributes![f.key]"
          :type="f.type === 'integer' ? 'number' : 'text'"
        />
      </label>
      <label class="field"
        >{{ t('resources.description')
        }}<textarea v-model="form.description" rows="4" maxlength="5000" />
      </label>
      <label class="field">{{ t('resources.tags') }}<input v-model="tags" /></label>
      <label class="field"
        >{{ t('resources.origin')
        }}<select v-model="form.origin_kind">
          <option v-for="v in ['original', 'known', 'unknown']" :key="v" :value="v">
            {{ t('resources.' + v) }}
          </option>
        </select></label
      >
      <label v-if="form.origin_kind === 'known'" class="field"
        >{{ t('resources.source') }}<input v-model="form.origin_source" required
      /></label>
      <label class="field">{{ t('resources.author') }}<input v-model="form.origin_author" /></label>
      <label class="field"
        >{{ t('resources.license') }}<input v-model="form.origin_license"
      /></label>
      <button class="btn btn-primary" :disabled="!meta?.upload_enabled">
        {{ t('common.next') }}
      </button>
    </form>
    <section v-if="step === 2" class="card stack">
      <h2>{{ t('resources.files') }} · {{ attachments.length }} / {{ meta?.max_files }}</h2>
      <label class="drop stack" @dragover.prevent @drop.prevent="add($event.dataTransfer?.files)"
        >{{ t('resources.drop') }} · {{ (meta?.max_bytes ?? 0) / 1048576 }} MiB
        <input
          type="file"
          multiple
          :disabled="busy"
          @change="add(($event.target as HTMLInputElement).files)"
      /></label>
      <progress v-if="busy" :value="progress" /><button v-if="busy" class="btn" @click="cancel">
        {{ t('common.cancel') }}
      </button>
      <p v-if="failure" role="alert">{{ t(failure) }}</p>
      <div v-for="(f, i) in attachments" :key="f.id" class="line split file">
        {{ f.name }}
        <RouterLink v-if="f.duplicate" :to="'/resources/' + f.duplicate" target="_blank">{{
          t('resources.duplicate')
        }}</RouterLink><button class="btn" @click="attachments.splice(i, 1)">
          {{ t('resources.delete') }}
        </button>
      </div>
      <div class="line">
        <button class="btn" :disabled="busy" @click="step = 1">{{ t('common.back') }}</button>
        <button
          v-for="submit in [false, true]"
          :key="String(submit)"
          class="btn"
          :class="{ 'btn-primary': submit }"
          :disabled="busy || !attachments.length || save.isPending.value"
          @click="finish(submit)"
        >
          {{ t(submit ? 'common.submit' : 'resources.draft') }}
        </button>
      </div>
    </section>
  </div>
</template>
