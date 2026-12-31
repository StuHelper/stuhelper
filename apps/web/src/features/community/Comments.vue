<script setup lang="ts">
import QuickModeration from '../moderation/QuickModeration.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useScopedPages, useScopedMutation, useFormat } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import StatusTag from '../../shared/ui/StatusTag.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import type { Schema } from '../../shared/school'
import EntryActions from './EntryActions.vue'
import type { Post, Comment, Receipt, Meta } from './api'
const props = defineProps<{ post: Post; meta?: Meta | null }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const toast = useToast(),
  format = useFormat()
const body = ref(''),
  anonymous = ref(false),
  target = ref<Comment>()
watch(() => props.meta?.allow_anonymous, (allowed) => {
  if (allowed === false) anonymous.value = false
}, { flush: 'sync' })
const path = { short_code: props.post.short_code }
const enabled = computed(() => !props.post.locked && props.meta?.posts_enabled)
function author(c: Comment) {
  return c.anonymous
    ? t('academic.author.anonymous') + ' · ' + c.anonymous_label
    : c.author?.display_name || t('common.unknown')
}
function thread(moderated: boolean) {
  return useScopedPages<Schema['CommunityPageCommunityComment']>({
    name: 'community-comments',
    args: () => [path.short_code, moderated],
    load: async (api, cursor) =>
      (
        await api().GET(
          moderated
            ? '/api/v1/me/posts/{short_code}/moderated-comments'
            : '/api/v1/community/posts/{short_code}/comments',
          { params: { path, query: { cursor, limit: 20 } } },
        )
      ).data!,
  })
}
const list = thread(false),
  mine = thread(true)
const sections = computed(() =>
  [list, mine].map((query, index) => {
    const items = query.data.value?.pages.flatMap((p) => p.items) ?? []
    const ids = new Set(items.map((c) => c.id))
    const groups = new Map<string, Comment[]>()
    for (const c of items) {
      const root = c.parent_id && ids.has(c.parent_id) ? c.parent_id : c.id
      const group = groups.get(root) ?? []
      group.push(c)
      groups.set(root, group)
    }
    return {
      index,
      rows: [...groups.values()].flat(),
      error: query.error.value,
      pending: query.isPending.value,
      next: query.data.value?.pages.at(-1)?.next_cursor ?? '',
      appending: query.isFetchingNextPage.value, appendError: query.isFetchNextPageError.value,
      more: () => query.fetchNextPage(),
      retry: () => query.refetch(),
    }
  }),
)
function refresh() {
  target.value = undefined
  void Promise.all([list.refetch(), mine.refetch()])
  emit('changed')
}
const send = useScopedMutation<Schema['NewComment'], Receipt>(
  async (http, body, key) =>
    (
      await http.api().POST('/api/v1/community/posts/{short_code}/comments', {
        params: { path, header: { 'Idempotency-Key': key } },
        body,
      })
    ).data!,
)
function submit() {
  if (!enabled.value || send.isPending.value || !body.value.trim()) return
  send.mutate(
    { body: body.value, anonymous: !!props.meta?.allow_anonymous && anonymous.value, parent_id: target.value?.id },
    {
      onSuccess: (r) => {
        body.value = ''
        anonymous.value = false
        toast(t('resources.' + r.state))
        refresh()
      },
    },
  )
}
</script>
<template>
  <section id="comments" class="card stack">
    <h2>{{ t('community.comments') }} · {{ format.number(post.comment_count) }}</h2>
    <form class="stack" @submit.prevent="submit">
      <div v-if="target" class="tools">
        {{ t('academic.replies.replyingTo', { name: author(target) })
        }}<button class="btn btn-sm" type="button" @click="target = undefined">
          {{ t('common.cancel') }}
        </button>
      </div>
      <textarea
        class="textarea"
        name="comment-body"
        v-model="body"
        required
        maxlength="4000"
        :aria-label="t('community.comments')"
        :disabled="!enabled || send.isPending.value"
      />
      <div class="tools">
        <label
          ><input
            type="checkbox"
            name="comment-anonymous"
            v-model="anonymous"
            :disabled="!enabled || !meta?.allow_anonymous || send.isPending.value"
          />
          {{ t('community.anonymous') }}</label
        >
        <button
          class="btn btn-primary"
          :disabled="!enabled || send.isPending.value || !body.trim()"
        >
          {{ t('common.submit') }}
        </button>
        <small v-if="post.locked">{{ t('community.locked') }}</small>
        <small v-else-if="meta?.moderation_mode === 'pending'">{{
          t('community.pendingHint')
        }}</small>
      </div>
      <ErrorNotice v-if="send.error.value" :code="errorCode(send.error.value)" :retryable="false" />
    </form>
    <template v-for="s in sections" :key="s.index">
      <PagedState
        v-if="!s.index || s.rows.length || s.error"
        :status="s.error ? 'error' : s.pending ? 'loading' : 'ready'"
        :count="s.rows.length"
        :error="errorCode(s.error)"
        :next="s.next"
        :appending="s.appending"
        :append-error="s.appendError"
        @more="s.more"
        @retry="s.retry"
      >
        <article
          v-for="c in s.rows"
          :key="c.id"
          class="community-comment stack-sm"
          :class="{ child: c.parent_id }"
        >
          <div class="tools">
            <bdi>{{ author(c) }}</bdi
            ><StatusTag v-if="c.is_post_author">{{ t('community.op') }}</StatusTag>
            <StatusTag v-if="s.index" tone="warning">{{
              t('resources.' + c.state)
            }}</StatusTag><small class="muted">{{ format.dateTime(c.created_at) }}</small>
            <QuickModeration module="community" :target="c" />
          </div>
          <p class="body" dir="auto">{{ c.body }}</p>
          <div class="tools">
            <button
              v-if="!s.index && !c.parent_id && enabled"
              class="btn btn-sm"
              @click="target = c"
            >
              {{ t('academic.review.reply') }}
            </button>
            <EntryActions :entry="c" @withdrawn="refresh" />
          </div>
        </article>
      </PagedState>
    </template>
  </section>
</template>
