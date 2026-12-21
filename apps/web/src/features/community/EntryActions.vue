<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useScopedMutation } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import { violationCategories } from '../moderation/categories'
import type { Schema } from '../../shared/school'
import type { Post, Comment } from './api'
const props = defineProps<{ entry: Post | Comment }>()
const emit = defineEmits<{ withdrawn: [] }>()
const { t } = useI18n()
const toast = useToast()
type Request = Schema['CommunityRequest']
const dialog = ref<Request['kind'] | 'withdraw'>(),
  reason = ref(''),
  category = ref('spam')
const change = useScopedMutation<{
  id: string
  code: string
  revision: number
  comment: boolean
  request?: Request
}>(async (http, { id, code, revision, comment, request }, key) => {
  const header = { 'Idempotency-Key': key }
  const api = http.api()
  const body = { expected_revision: revision }
  if (comment) {
    const params = { path: { id }, header }
    if (request)
      await api.POST('/api/v1/community/comments/{id}/requests', { params, body: request })
    else await api.DELETE('/api/v1/community/comments/{id}', { params, body })
  } else {
    const params = { path: { short_code: code }, header }
    if (request)
      await api.POST('/api/v1/community/posts/{short_code}/requests', { params, body: request })
    else await api.DELETE('/api/v1/community/posts/{short_code}', { params, body })
  }
})
function show(kind: typeof dialog.value) {
  change.reset()
  reason.value = ''
  dialog.value = kind
}
function submit() {
  const kind = dialog.value
  if (!kind || change.isPending.value) return
  const { id, short_code, revision } = props.entry
  change.mutate(
    {
      id,
      code: short_code,
      revision,
      comment: 'post_id' in props.entry,
      request:
        kind === 'withdraw'
          ? undefined
          : {
              kind,
              category: kind === 'report' ? category.value : undefined,
              reason: reason.value.trim(),
            },
    },
    {
      onSuccess: () => {
        dialog.value = undefined
        if (kind === 'withdraw') emit('withdrawn')
        else toast(t('resources.sent'))
      },
    },
  )
}
</script>
<template>
  <button
    v-if="entry.mine && ['pending', 'published'].includes(entry.state)"
    class="btn btn-sm btn-danger"
    @click="show('withdraw')"
  >
    {{ t('resources.withdraw') }}
  </button>
  <button
    v-if="entry.mine && ['hidden', 'removed'].includes(entry.state)"
    class="btn btn-sm"
    @click="show('appeal')"
  >
    {{ t('resources.appeal') }}
  </button>
  <button
    v-if="!entry.mine && entry.state === 'published'"
    class="btn btn-sm"
    @click="show('report')"
  >
    {{ t('resources.report') }}
  </button>
  <ConfirmDialog
    :open="dialog === 'withdraw'"
    danger
    :title="t('community.withdraw')"
    :busy="change.isPending.value"
    :error="change.error.value ? errorCode(change.error.value) : ''"
    @cancel="dialog = undefined"
    @confirm="submit"
  />
  <SheetDialog
    v-if="dialog && dialog !== 'withdraw'"
    open
    :title="t('resources.' + dialog)"
    @close="!change.isPending.value && (dialog = undefined)"
  >
    <form class="stack" @submit.prevent="submit">
      <AppSelect
        v-if="dialog === 'report'"
        v-model="category"
        class="select"
        :aria-label="t('common.filters')"
        ><option v-for="v in violationCategories" :key="v" :value="v">
          {{ t('violation.categories.' + v + '.name') }}
        </option></AppSelect
      >
      <label class="field"
        >{{ t('resources.reason')
        }}<textarea class="textarea" v-model="reason" required maxlength="500" />
      </label>
      <ErrorNotice
        v-if="change.error.value"
        :code="errorCode(change.error.value)"
        :retryable="false"
      />
      <button class="btn btn-primary" :disabled="change.isPending.value || !reason.trim()">
        {{ t('common.submit') }}
      </button>
    </form></SheetDialog
  >
</template>
