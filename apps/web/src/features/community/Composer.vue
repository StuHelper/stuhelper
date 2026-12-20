<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormat, useScopedMutation, useRuntime, errorKey, errorCode } from '@stuhelper/vue-core'
import { useLeaveGuard } from '../../shared/composables/leave'
import { askConfirm } from '../../shared/ui/confirm'
import SideDrawer from '../../shared/ui/SideDrawer.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import TagInput from '../../shared/ui/TagInput.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import LinkedTarget from './LinkedTarget.vue'
import type { Schema } from '../academic/api'
import { useMeta, channels, zones, type Post, type NewPost, type Receipt } from './api'
import './community.css'
const props = defineProps<{
  school: string
  campuses?: Schema['Campus'][]
  campus?: string
  zone?: string
  channel?: string
  post?: Post
}>()
const emit = defineEmits<{ close: []; saved: [result: Receipt] }>()
const { t } = useI18n()
const format = useFormat()
const { http, sessionEpoch } = useRuntime()
const { data: meta, error, refetch } = useMeta(() => props.school)
const post = props.post
// Unpublished responses omit contact details. Preserve the stored aid object on a pending edit.
const canEditAid = post?.state !== 'pending'
const zone = post?.zone ?? (props.zone === 'mutual_aid' ? 'mutual_aid' : 'square')
const form = reactive({
  title: post?.title ?? '',
  body: post?.body ?? '',
  zone,
  channel: channels(zone).find((k) => k === (post?.channel || props.channel)) ?? channels(zone)[0],
  campus_id: props.campuses?.find((c) => c.slug === props.campus)?.id ?? '',
  anonymous: post?.anonymous ?? false,
  tags: post?.tags.slice() ?? [],
  linked_kind: post?.linked_kind ?? '',
  linked_id: post?.linked_id ?? '',
  location: post?.mutual_aid?.location ?? '',
  time: post?.mutual_aid?.time_hint ?? '',
  contact: post?.mutual_aid?.contact_hint ?? '',
})
watch(
  () => form.zone,
  (z) => {
    form.channel = channels(z)[0]
  },
)
const images = ref(
  post?.images.map((i) => ({ id: i.media_asset_id, name: format.value.bytes(i.size_bytes) })) ?? [],
)
const snapshot = () => JSON.stringify([form, images.value])
const initial = snapshot()
const limit = 10 * 1024 * 1024
const busy = ref(false),
  progress = ref(0),
  failure = ref('')
let upload: AbortController | undefined
function cancel() {
  upload?.abort()
}
onBeforeUnmount(cancel)
watch(sessionEpoch, cancel, { flush: 'sync' })
const create = useScopedMutation<Schema['CreateUploadBody'], Schema['Upload']>(
  async (http, body, key) => {
    const signal = upload!.signal
    signal.throwIfAborted()
    return (
      await http.api().POST('/api/v1/media/uploads', {
        params: { query: { school: props.school }, header: { 'Idempotency-Key': key } },
        body,
        signal,
      })
    ).data!
  },
)
async function add(input: HTMLInputElement) {
  const files = Array.from(input.files ?? [])
  input.value = ''
  if (!files.length || busy.value) return
  failure.value = ''
  if (files.length + images.value.length > 9) {
    failure.value = 'error.invalid'
    return
  }
  if (files.some((f) => f.size > limit)) {
    failure.value = 'error.payload_too_large'
    return
  }
  if (files.some((f) => !/^image\/(png|jpeg|gif|webp)$/.test(f.type))) {
    failure.value = 'error.unsupported_media_type'
    return
  }
  busy.value = true
  upload = new AbortController()
  const signal = AbortSignal.any([upload.signal, http.binarySignal])
  try {
    for (const file of files) {
      progress.value = 0
      signal.throwIfAborted()
      const info = await create.mutateAsync({
        filename: file.name,
        purpose: 'community_image',
        declared_size: file.size,
      })
      signal.throwIfAborted()
      const asset = await http.upload({
        id: info.id,
        file,
        offset: info.uploaded_bytes,
        signal,
        progress: (n) => (progress.value = n / file.size),
      })
      signal.throwIfAborted()
      images.value.push({
        id: asset.asset_id!,
        name: file.name + ' · ' + format.value.bytes(file.size),
      })
    }
  } catch (e) {
    if (!signal.aborted || create.error.value) failure.value = errorKey(e)
  } finally {
    busy.value = false
  }
}
const save = useScopedMutation<NewPost, Receipt>(async (http, body, key) => {
  const header = { 'Idempotency-Key': key }
  if (!post)
    return (
      await http.api().POST('/api/v1/schools/{school}/community/posts', {
        params: { header, path: { school: props.school } },
        body,
      })
    ).data!
  const {
    title,
    body: text,
    tags,
    anonymous,
    linked_kind,
    linked_id,
    media_asset_ids,
    mutual_aid,
  } = body
  return (
    await http.api().PATCH('/api/v1/community/posts/{short_code}', {
      params: { header, path: { short_code: post.short_code } },
      body: {
        title,
        body: text,
        tags,
        anonymous,
        linked_kind,
        linked_id,
        media_asset_ids,
        mutual_aid,
        expected_revision: post.revision,
      },
    })
  ).data!
})
const sending = save.isPending
let finished = false
const warning = () =>
  !finished && (busy.value || sending.value || initial !== snapshot())
    ? t('common.leaveUnsaved')
    : ''
useLeaveGuard(warning, { query: ['school'] })
async function close() {
  if (sending.value) return
  if (!warning() || (await askConfirm(warning()))) emit('close')
}
const valid = computed(
  () =>
    meta.value?.posts_enabled &&
    !busy.value &&
    !sending.value &&
    form.title.trim() &&
    form.body.trim() &&
    (!form.linked_kind || form.linked_id) &&
    (!form.anonymous || meta.value?.allow_anonymous),
)
function submit() {
  if (!valid.value) return
  const {
    zone,
    channel,
    title,
    body,
    tags,
    anonymous,
    linked_kind,
    linked_id,
    campus_id,
    location,
    time,
    contact,
  } = form
  save.mutate(
    {
      zone,
      channel,
      title,
      body,
      tags: [...tags],
      anonymous,
      linked_kind,
      linked_id: linked_id || undefined,
      campus_id: campus_id || undefined,
      media_asset_ids: images.value.map((i) => i.id),
      mutual_aid:
        zone === 'mutual_aid' && canEditAid
          ? { location, time_hint: time, contact_hint: contact }
          : undefined,
    },
    {
      onSuccess: (r) => {
        finished = true
        emit('saved', r)
      },
    },
  )
}
</script>
<template>
  <SideDrawer
    open
    :title="t(post ? 'community.edit' : 'community.new')"
    :note="meta?.moderation_mode === 'pending' ? t('community.pendingHint') : ''"
    @close="close"
  >
    <form class="community" @submit.prevent="submit">
      <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
      <fieldset class="community" :disabled="sending">
        <label class="field"
          >{{ t('resources.name')
          }}<input name="post-title" class="input" v-model="form.title" required maxlength="120"
        /></label>
        <label class="field"
          >{{ t('community.body')
          }}<textarea
            name="post-body"
            class="textarea"
            rows="6"
            v-model="form.body"
            required
            maxlength="8000"
          />
        </label>
        <div v-if="!post" class="fields">
          <label class="field"
            >{{ t('community.zone')
            }}<AppSelect class="select" name="post-zone" v-model="form.zone"
              ><option v-for="z in zones" :key="z" :value="z">
                {{ t('community.' + z) }}
              </option></AppSelect
            ></label
          >
          <label class="field"
            >{{ t('community.channel')
            }}<AppSelect class="select" name="post-channel" v-model="form.channel"
              ><option v-for="k in channels(form.zone)" :key="k" :value="k">
                {{ t('community.' + k) }}
              </option></AppSelect
            ></label
          >
          <label class="field"
            >{{ t('catalog.campus')
            }}<AppSelect class="select" v-model="form.campus_id"
              ><option value="">{{ t('common.notSpecified') }}</option>
              <option v-for="c in campuses" :key="c.id" :value="c.id">
                {{ c.name }}
              </option></AppSelect
            ></label
          >
        </div>
        <div v-if="canEditAid && form.zone === 'mutual_aid'" class="aid stack">
          <label v-for="k in ['location', 'time', 'contact'] as const" :key="k" class="field"
            >{{ t('community.' + k)
            }}<input class="input" :name="'post-' + k" v-model="form[k]" maxlength="200"
          /></label>
        </div>
        <TagInput v-model="form.tags" :label="t('resources.tags')" :max="4" />
        <LinkedTarget
          :school="school"
          :kind="form.linked_kind"
          :id="form.linked_id"
          :label="post?.linked_short_code"
          @change="
            (k, id) => {
              form.linked_kind = k
              form.linked_id = id
            }
          "
        />
        <label class="tools"
          ><input
            type="checkbox"
            name="post-anonymous"
            v-model="form.anonymous"
            :disabled="!meta?.allow_anonymous && !form.anonymous"
          />{{ t('community.anonymous') }}</label
        >
        <label class="field"
          >{{ t('community.image') }} · {{ images.length }} / 9
          <small>PNG, JPEG, WebP, GIF · {{ format.bytes(limit) }}</small>
          <input
            type="file"
            name="post-images"
            multiple
            accept="image/png,image/jpeg,image/webp,image/gif"
            :disabled="busy || images.length >= 9"
            @change="add($event.target as HTMLInputElement)"
        /></label>
        <div v-if="busy" class="tools">
          <progress :value="progress" /><button type="button" class="btn" @click="cancel">
            {{ t('common.cancel') }}
          </button>
        </div>
        <p v-if="failure" role="alert">{{ t(failure) }}</p>
        <div v-for="(image, i) in images" :key="image.id" class="tools">
          {{ image.name
          }}<button type="button" class="btn btn-sm" :disabled="busy" @click="images.splice(i, 1)">
            {{ t('resources.delete') }}
          </button>
        </div>
      </fieldset>
      <ErrorNotice v-if="save.error.value" :code="errorCode(save.error.value)" :retryable="false" />
      <button class="btn btn-primary" :disabled="!valid">{{ t('common.submit') }}</button>
    </form>
  </SideDrawer>
</template>
<style scoped>
fieldset {
  border: 0;
  padding: 0;
  margin: 0;
  min-inline-size: 0;
}
input {
  max-inline-size: 100%;
}
</style>
