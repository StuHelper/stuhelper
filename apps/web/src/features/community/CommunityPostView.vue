<script setup lang="ts">
import { useVisibleContent } from '../../shared/composables/visibleContent'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useScopedQuery, useScopedMutation, errorCode } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import AppSelect from '../../shared/ui/AppSelect.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import type { Schema } from '../../shared/school'
import { isStub, useMeta, type Receipt } from './api'
import Composer from './Composer.vue'
import EntryActions from './EntryActions.vue'
import Comments from './Comments.vue'
import PostCard from './PostCard.vue'
import './community.css'
const { t } = useI18n()
const toast = useToast(),
  router = useRouter(),
  route = useRoute()
const code = computed(() => String(route.params.code))
const detail = useScopedQuery(
  'community-detail',
  async (api) =>
    (
      await api().GET('/api/v1/community/posts/{short_code}', {
        params: { path: { short_code: code.value } },
      })
    ).data!,
  () => code.value,
  { refetchOnWindowFocus: true },
)
const { error, refetch } = detail
const data = useVisibleContent(detail)
const post = computed(() => (data.value && !isStub(data.value) ? data.value : undefined))
const meta = useMeta(() => post.value?.school ?? '')
const editing = ref(false)
const statuses = ['open', 'in_progress', 'completed', 'closed'] as const
const status = useScopedMutation<{ short_code: string; body: Schema['StatusChangeBody'] }>(
  async (http, { short_code, body }, key) => {
    await http.api().PATCH('/api/v1/community/posts/{short_code}/mutual-aid-status', {
      params: { path: { short_code }, header: { 'Idempotency-Key': key } },
      body,
    })
    await refetch()
  },
)
function update(value: string) {
  const next = statuses.find((s) => s === value)
  if (next && post.value)
    status.mutate({
      short_code: code.value,
      body: { status: next, expected_revision: post.value.revision },
    })
}
watch(code, () => {
  editing.value = false
  status.reset()
})
function refresh() {
  void refetch()
}
function saved(r: Receipt) {
  editing.value = false
  toast(t('resources.' + r.state))
  if (r.state === 'pending') void router.replace('/me/posts')
  else refresh()
}
</script>
<template>
  <div class="community appear">
    <PageHeader
      :title="post?.title || t('community.title')"
      back="/community"
      :back-label="t('community.title')"
    />
    <AsyncState
      :status="error ? 'error' : data ? 'ready' : 'loading'"
      skeleton="detail"
      :error="errorCode(error)"
      @retry="refresh"
    >
      <template v-if="post">
        <p v-if="post.unavailable_reason" class="notice notice-warning" role="alert">
          {{ t('community.unavailable') }}
        </p>
        <PostCard :key="post.id" :post="post" detail @changed="refresh">
          <template #status>
            <AppSelect
              v-if="post.mine && post.mutual_aid"
              class="select"
              name="aid-status"
              :aria-label="t('community.mutual_aid')"
              :disabled="status.isPending.value || post.locked || !meta.data.value?.posts_enabled"
              :model-value="post.mutual_aid.status"
              @update:model-value="update"
            >
              <option v-for="s in statuses" :key="s" :value="s">
                {{ t('community.' + s) }}
              </option></AppSelect
            >
          </template>
          <button
            v-if="post.mine && !post.locked && meta.data.value?.posts_enabled"
            class="btn btn-sm"
            @click="editing = true"
          >
            {{ t('community.edit') }}
          </button>
          <EntryActions :entry="post" @withdrawn="router.replace('/me/posts')" />
        </PostCard>
        <ErrorNotice
          v-if="status.error.value"
          :code="errorCode(status.error.value)"
          :retryable="false"
        />
        <ErrorNotice
          v-if="meta.error.value"
          :code="errorCode(meta.error.value)"
          @retry="meta.refetch()"
        />
        <Comments
          v-if="!post.unavailable_reason"
          :key="post.id"
          :post="post"
          :meta="meta.data.value"
          @changed="refresh"
        />
        <Composer
          v-if="editing"
          :school="post.school"
          :post="post"
          @close="editing = false"
          @saved="saved"
        />
      </template>
      <EmptyState v-else-if="data" :text="t('community.unavailable')" />
    </AsyncState>
  </div>
</template>
