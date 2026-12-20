<script setup lang="ts">
import { computed, ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useScopedMutation, useScopedQuery, errorKey } from '@stuhelper/vue-core'
import type { Schema } from '../academic/api'
import { violationCategories } from '../moderation/categories'
import Preview from './Preview.vue'
import './resources.css'
const route = useRoute(),
  { t } = useI18n()
const code = computed(() => String(route.params.code))
const {
  data: r,
  error,
  refetch,
} = useScopedQuery(
  'resource',
  async (api) =>
    (
      await api().GET('/api/v1/resources/{short_code}', {
        params: { path: { short_code: code.value } },
      })
    ).data!,
  () => code.value,
)
// Revalidate live visibility when the reader returns from another tab.
function refresh() {
  void refetch()
}
onMounted(() => window.addEventListener('focus', refresh))
onBeforeUnmount(() => window.removeEventListener('focus', refresh))
const index = ref(0)
watch(code, () => (index.value = 0))
const file = computed(() => r.value?.version.files[index.value])
const base = computed(() => '/api/v1/resources/' + code.value + '/files/' + file.value?.id)
const dialog = ref<HTMLDialogElement>(),
  reason = ref(''),
  category = ref('spam'),
  kind = ref<Schema['RequestBody']['kind']>('report')
const send = useScopedMutation<Schema['RequestBody']>(async (http, body, key) => {
  await http.api().POST('/api/v1/resources/{id}/requests', {
    params: { path: { id: r.value!.id }, header: { 'Idempotency-Key': key } },
    body,
  })
  dialog.value?.close()
  reason.value = ''
  await refetch()
})
</script>
<template>
  <div class="resources appear">
    <RouterLink to="/resources">{{ t('resources.title') }}</RouterLink>
    <p v-if="error" role="alert">{{ t(errorKey(error)) }}</p>
    <template v-else-if="r">
      <header class="stack">
        <h1>{{ r.version.title }}</h1>
        <div class="muted">
          {{ r.course_name }} · <bdi>{{ r.uploader ?? t('common.unknown') }}</bdi> ·
          {{ r.version.tags?.join(' · ') }}
        </div>
      </header>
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
            <small>{{ file.mime_type }} · {{ file.size_bytes }} B</small
            ><a class="btn btn-primary" :href="base + '/download'" download>{{
              t('resources.download')
            }}</a>
          </div>
          <Preview :key="file.id" :file="file" :url="base + '/preview'"
        /></template>
      </section>
      <div class="line">
        <button
          class="btn"
          @click="
            () => {
              kind = r.mine ? 'delete_request' : 'report'
              dialog?.showModal()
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
      <dialog ref="dialog">
        <form
          class="stack"
          @submit.prevent="
            send.mutate({ kind, reason, category: kind === 'report' ? category : undefined })
          "
        >
          <h2>{{ t('resources.' + kind) }}</h2>
          <select v-if="kind === 'report'" v-model="category" :aria-label="t('resources.category')">
            <option v-for="v in violationCategories" :key="v" :value="v">
              {{ t('violation.categories.' + v + '.name') }}
            </option>
          </select>
          <label class="field"
            >{{ t('resources.reason') }}<textarea v-model="reason" required maxlength="500" />
          </label>
          <p v-if="send.error.value" role="alert">{{ t(errorKey(send.error.value)) }}</p>
          <div class="line">
            <button class="btn" type="button" @click="dialog?.close()">
              {{ t('common.cancel') }}</button><button
              class="btn btn-primary"
              :disabled="send.isPending.value"
            >
              {{ t('common.submit') }}
            </button>
          </div>
        </form>
      </dialog>
    </template>
  </div>
</template>
