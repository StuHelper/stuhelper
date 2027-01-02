<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormat, useRuntime } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import { useReviewReplies, useReview, type Review } from './api'
import { useAuthorName } from './presentation'
import ReviewCard from './ReviewCard.vue'
import ReviewEditor from './ReviewEditor.vue'

// Defer loading a discussion until visible. Show two replies and expand in place.
const props = defineProps<{ root: Review; count?: number; composing: boolean; focusId?: string }>()
const emit = defineEmits<{ compose: [target: Review | undefined]; close: [] }>()
const { t } = useI18n()
const { sessionEpoch } = useRuntime()
const format = useFormat()
const toast = useToast()
const authorName = useAuthorName()
const shownCount = 2

const element = ref<HTMLElement>()
const inView = ref(Boolean(props.focusId))
const expanded = ref(Boolean(props.focusId))
const focusTargetId = ref(props.focusId ?? '')
const focusedId = ref(props.focusId)
const target = shallowRef<Review>()
let observer: IntersectionObserver | undefined
let lastScrolledFocusId = ''

const thread = useReview(() =>
  (inView.value && props.count) || expanded.value ? props.root.short_code : undefined,
)
const syncedThread = shallowRef<typeof thread.data.value>()
const posted = shallowRef<Review[]>([])
watch(
  [sessionEpoch, () => props.root.short_code],
  () => {
    syncedThread.value = undefined
    posted.value = []
  },
  { flush: 'sync' },
)
watch(
  [thread.data, thread.isError],
  ([value, errored]) => {
    if (errored) syncedThread.value = undefined
    else if (value !== undefined) syncedThread.value = value
  },
  { immediate: true },
)
const activeThread = computed(() =>
  thread.data.value ?? (thread.isError.value ? undefined : syncedThread.value),
)
const replies = useReviewReplies(
  () => props.root.short_code,
  () => thread.data.value,
  () => focusTargetId.value,
)
const rows = computed(() => {
  const merged = new Map<string, Review>()
  for (const row of activeThread.value?.replies ?? []) merged.set(row.id, row)
  for (const page of replies.data.value?.pages ?? []) {
    for (const row of page.items) merged.set(row.id, row)
    for (const row of page.focused_chain ?? []) merged.set(row.id, row)
  }
  for (const row of posted.value) {
    // A just-published reply inherits its thread's current reader mark until refetched.
    if (!merged.has(row.id)) merged.set(row.id, { ...row, reader_mark: props.root.reader_mark })
  }
  return [...merged.values()]
})
const visible = computed(() => (expanded.value ? rows.value : rows.value.slice(0, shownCount)))
const remaining = computed(() => Math.max(0, (props.count ?? 0) - visible.value.length))
const loading = computed(() => thread.isFetching.value || replies.isFetching.value)
const failed = computed(() => thread.isError.value || replies.isError.value)
const more = computed(() => replies.hasNextPage.value || (!expanded.value && remaining.value > 0))

async function scrollToFocusedReply(id: string) {
  if (!id || lastScrolledFocusId === id) return
  focusedId.value = id
  await nextTick()
  const card = element.value?.querySelector<HTMLElement>(`#review-${CSS.escape(id)}`)
  if (card) {
    lastScrolledFocusId = id
    card.tabIndex = -1
    card.focus({ preventScroll: true })
    card.scrollIntoView({ block: 'center' })
  }
}

watch(
  [focusTargetId, () => visible.value.some((row) => row.id === focusTargetId.value)],
  ([id, present]) => {
    if (id && present) {
      void scrollToFocusedReply(id)
    }
  },
  { immediate: true },
)

function expand() {
  if (thread.isError.value) return void thread.refetch()
  if (replies.isError.value && !replies.isFetchNextPageError.value) return void replies.refetch()
  if (expanded.value) void replies.fetchNextPage()
  expanded.value = true
}

onMounted(() => {
  if (props.focusId) return
  if (typeof IntersectionObserver === 'undefined' || !element.value) {
    inView.value = true
    return
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return
      observer?.disconnect()
      inView.value = true
    },
    { rootMargin: '200px 0px' },
  )
  observer.observe(element.value)
})
onBeforeUnmount(() => observer?.disconnect())

// Each reply joins the group of the first reply in its chain. A parent that is not loaded
// yet (or was removed) leaves the reply at the top level rather than hiding it.
const groups = computed(() => {
  const byId = new Map(visible.value.map((row) => [row.id, row]))
  const top = (row: Review): Review => {
    let current = row
    for (let depth = 0; depth < 50; depth++) {
      const parent = current.parent_id ? byId.get(current.parent_id) : undefined
      if (!parent) return current
      current = parent
    }
    return current
  }
  const result = new Map<string, { head: Review; children: Review[] }>()
  for (const row of visible.value) {
    const head = top(row)
    const group = result.get(head.id) ?? { head, children: [] }
    if (head.id !== row.id) group.children.push(row)
    result.set(head.id, group)
  }
  return [...result.values()]
})
// The name a nested reply answers, when it answers someone other than its group's head.
function answers(row: Review, head: Review) {
  if (!row.parent_id || row.parent_id === head.id) return ''
  const parent = visible.value.find((item) => item.id === row.parent_id)
  return parent ? authorName(parent) : ''
}

function compose(row?: Review) {
  target.value = row
  emit('compose', row)
}
watch(
  () => props.composing,
  (open) => {
    if (!open) target.value = undefined
  },
)

function submitted(result: Review) {
  toast(t(result.state === 'published' ? 'academic.editor.published' : 'academic.editor.pending'))
  target.value = undefined
  if (result.state === 'published') {
    posted.value = [...posted.value.filter((row) => row.id !== result.id), result]
    expanded.value = true
    lastScrolledFocusId = ''
    focusTargetId.value = result.id
  }
  emit('close')
}
</script>

<template>
  <section
    data-protected-content
    ref="element"
    class="thread"
    :class="{ filled: groups.length || composing }"
    :aria-label="t('academic.replies.title')"
  >
    <ol v-if="groups.length" class="thread-groups">
      <li v-for="group in groups" :key="group.head.id" class="thread-group">
        <ReviewCard
          :review="group.head"
          nested
          :focused="group.head.id === focusedId"
          reply-enabled
          @reply="compose"
        />
        <ol v-if="group.children.length" class="thread-children">
          <li v-for="row in group.children" :key="row.id">
            <ReviewCard
              :review="row"
              nested
              :focused="row.id === focusedId"
              :answers="answers(row, group.head)"
              reply-enabled
              @reply="compose"
            />
          </li>
        </ol>
      </li>
    </ol>

    <div v-if="more || failed" class="thread-more">
      <button
        class="link-button"
        type="button"
        :disabled="loading"
        :aria-busy="loading || undefined"
        @click="expand()"
      >
        {{
          failed
            ? t('common.retry')
            : !expanded && remaining
              ? t('academic.replies.expandCount', { count: format.number(remaining) })
              : t('academic.replies.loadMore')
        }}
      </button>
    </div>

    <div v-if="composing" class="thread-composer">
      <p v-if="target" class="thread-target">
        <span>{{ t('academic.replies.replyingTo', { name: authorName(target) }) }}</span>
        <button class="link-button" type="button" @click="target = undefined">
          {{ t('academic.replies.cancelTarget') }}
        </button>
      </p>
      <!-- One editor for the whole thread: choosing another reply only changes whom it
           answers, so text already typed stays. -->
      <ReviewEditor
        inline
        kind="reply"
        :leave-query="['tab', 'term', 'teacher', 'course', 'sort', 'review', 'reply', 'write', 'school']"
        :target-id="root.target_id"
        :school-id="root.school"
        :root-code="root.short_code"
        :target-kind="root.target_kind"
        :can-teacher-reply="(target ?? root).can_teacher_reply"
        :parent-id="target?.id ?? root.id"
        :placeholder="t('academic.replies.placeholder', { name: authorName(target ?? root) })"
        @submitted="submitted"
        @cancel="emit('close')"
      />
    </div>
  </section>
</template>
<style scoped>
.thread.filled { display: grid; gap: .75rem; padding: .75rem .875rem; border-radius: var(--radius); background: var(--fill); animation: thread-in .3s var(--ease-out); cursor: auto; }
@keyframes thread-in { from { opacity: 0; transform: translateY(-4px); } }
.thread-groups { display: grid; gap: .875rem; margin: 0; padding: 0; list-style: none; }
.thread-group { display: grid; gap: .5rem; }
/* Replies to a reply sit one step in, joined to their group by a thin line on the start side. */
.thread-children { display: grid; gap: .5rem; margin: 0; padding: 0; padding-inline-start: .75rem; margin-inline-start: 1rem; border-inline-start: 2px solid var(--separator); list-style: none; }
.thread-more { display: flex; }
.link-button { padding: 0; border: 0; background: none; color: var(--accent); font: inherit; font-size: .8125rem; font-weight: 550; cursor: pointer; }
.link-button:hover { text-decoration: underline; text-underline-offset: .15em; }
.link-button:disabled { opacity: .6; cursor: default; }
/* Touch: "more replies" and similar text buttons get a 40px target with 12px side room. */
@media (pointer: coarse) { .link-button { min-block-size: 40px; padding-inline: 12px; margin-inline-start: -12px; } }
.thread-composer { display: grid; gap: .375rem; padding-block-start: .25rem; }
 @media (max-width: 600px) { .thread.filled { padding: .625rem .75rem; } .thread-children { margin-inline-start: .25rem; padding-inline-start: .625rem; } }
.thread-target { display: flex; flex-wrap: wrap; align-items: center; gap: .25rem .75rem; margin: 0; color: var(--label-2); font-size: .8125rem; }
</style>
