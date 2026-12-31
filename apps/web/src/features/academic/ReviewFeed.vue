<script setup lang="ts">
import AppSelect from '../../shared/ui/AppSelect.vue'
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useRuntime } from '@stuhelper/vue-core'
import { usePageFilters } from '../../shared/pageFilters'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import { useComposer, useFeed, useReview, useReviewAPI, type Draft } from './api'
import ReviewCard from './ReviewCard.vue'

const props = defineProps<{
  kind: 'course' | 'mentor'
  schoolId: string
  targetId: string
  teaching?: boolean
  courses?: readonly { id: string; name: string }[]
  pinnedId?: string
  focusReply?: string
}>()
const { t } = useI18n()
const { sessionEpoch } = useRuntime()
const urlFilters = usePageFilters(['term', 'teacher', 'course', 'sort'] as const, {
  defaults: { sort: 'votes' },
})
function selection(key: 'term' | 'teacher' | 'course') {
  return computed({
    get: () => urlFilters.values.value[key],
    set: (value: string) => urlFilters.replace({ [key]: value || undefined }),
  })
}
const term = selection('term')
const teacher = selection('teacher')
const course = selection('course')
const sort = computed<'recent' | 'votes' | 'rating' | 'replies'>({
  get: () => {
    const raw = urlFilters.values.value.sort
    return raw === 'recent' || raw === 'rating' || raw === 'replies' ? raw : 'votes'
  },
  set: (value) => urlFilters.replace({ sort: value }),
})
const filters = useComposer(
  () => props.schoolId,
  props.teaching || props.kind === 'mentor' ? 'teacher' : 'course',
  () => props.targetId,
)
const emit = defineEmits<{ resume: [draft: Draft] }>()
const { getDraft } = useReviewAPI()
const draftId = computed(() => !props.teaching && props.kind === 'course' && filters.data.value?.draft_ids?.[0])
const resuming = ref(false)
const resumeError = ref('')
async function resumeDraft() {
  const id = draftId.value
  if (!id || resuming.value) return
  resuming.value = true
  resumeError.value = ''
  try {
    const draft = await getDraft(id)
    if (id === draftId.value) emit('resume', draft)
  } catch (error) {
    resumeError.value = errorCode(error)
  } finally {
    resuming.value = false
  }
}
const feed = useFeed(
  () => props.schoolId,
  () => ({
    kind: props.kind,
    sort: sort.value,
    target_kind: props.kind === 'mentor' ? 'teacher' : 'course',
    target_id: props.teaching ? course.value || undefined : props.targetId,
    term_id: props.kind === 'course' ? term.value || undefined : undefined,
    teacher_id: props.teaching
      ? props.targetId
      : props.kind === 'course'
        ? teacher.value || undefined
        : undefined,
  }),
)
const pinned = useReview(() => props.pinnedId)
// Preserve mounted review cards across transient 403 cache purges (e.g. a failed reply
// submission) and refetches so open inline reply editors and their drafts stay intact.
const syncedFeed = shallowRef<typeof feed.data.value>()
watch(
  [
    sessionEpoch,
    () => props.schoolId,
    () => props.targetId,
    () => props.kind,
    () => props.teaching,
    sort,
    term,
    teacher,
    course,
  ],
  () => {
    syncedFeed.value = undefined
  },
  { flush: 'sync' },
)
watch(
  [feed.data, feed.isError],
  ([value, errored]) => {
    if (errored) syncedFeed.value = undefined
    else if (value !== undefined) syncedFeed.value = value
  },
  { immediate: true },
)
const syncedPin = shallowRef<typeof pinned.data.value>()
watch(
  [sessionEpoch, () => props.pinnedId],
  () => {
    syncedPin.value = undefined
  },
  { flush: 'sync' },
)
watch(
  [pinned.data, pinned.isError],
  ([value, errored]) => {
    if (errored) syncedPin.value = undefined
    else if (value !== undefined) syncedPin.value = value
  },
  { immediate: true },
)
const activeFeed = computed(() =>
  feed.data.value ?? (feed.isError.value ? undefined : syncedFeed.value),
)
const activePin = computed(() =>
  pinned.data.value ?? (pinned.isError.value ? undefined : syncedPin.value),
)
const pin = computed(() => {
  if (!props.pinnedId) return undefined
  const row = activePin.value
  return row &&
    row.school === props.schoolId &&
    row.kind === props.kind &&
    row.target_id === props.targetId
    ? row
    : undefined
})
watch(
  pin,
  async (row, previous) => {
    if (!row || previous?.id === row.id || props.focusReply) return
    await nextTick()
    document.getElementById(`review-${row.id}`)?.scrollIntoView({ block: 'start' })
  },
  { immediate: true },
)
const listed = computed(
  () =>
    activeFeed.value?.pages.flatMap((page) => page.items).filter((row) => row.id !== pin.value?.id) ??
    [],
)
const choices = (items?: readonly { id: string; name: string }[]) => [
  { value: '', label: t('common.all') },
  ...(items ?? []).map((item) => ({ value: item.id, label: item.name })),
]
const termChoices = computed(() => choices(filters.data.value?.terms))
const teacherChoices = computed(() => choices(props.teaching ? [] : filters.data.value?.teachers))
const courseChoices = computed(() => choices(props.teaching ? props.courses : []))
</script>

<template>
  <div class="stack feed">
    <button v-if="draftId" class="btn resume-draft" type="button" :disabled="resuming" @click="resumeDraft">
      {{ t('academic.draft.resume') }}
    </button>
    <ErrorNotice v-if="resumeError" :code="resumeError" :retryable="false" />
    <div v-if="kind === 'course' || listed.length > 1" class="row feed-filters">
      <!-- Dropdowns keep the row short however many terms or teachers there are; a long list opens with a search field. -->
      <label v-if="kind === 'course' && termChoices.length > 1" class="feed-sort">
        <span class="field-label">{{ t('academic.feed.term') }}</span>
        <AppSelect v-model="term" class="select">
          <option v-for="item in termChoices" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </AppSelect>
      </label>
      <label v-if="kind === 'course' && teacherChoices.length > 1" class="feed-sort">
        <span class="field-label">{{ t('academic.feed.teacher') }}</span>
        <AppSelect v-model="teacher" class="select">
          <option v-for="item in teacherChoices" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </AppSelect>
      </label>
      <label v-if="kind === 'course' && courseChoices.length > 1" class="feed-sort">
        <span class="field-label">{{ t('academic.course') }}</span>
        <AppSelect v-model="course" class="select">
          <option v-for="item in courseChoices" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </AppSelect>
      </label>
      <label class="feed-sort">
        <span class="field-label">{{ t('academic.feed.sort') }}</span>
        <AppSelect v-model="sort" class="select">
          <option value="votes">{{ t('academic.feed.upvotes') }}</option>
          <option value="recent">{{ t('academic.feed.newest') }}</option>
          <option value="rating">{{ t('browse.mostRecommended') }}</option>
          <option value="replies">{{ t('academic.replies.title') }}</option>
        </AppSelect>
      </label>
    </div>
    <AsyncState
      v-if="pinnedId"
      :status="pinned.isError.value ? 'error' : !activePin && pinned.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(pinned.error.value)"
      @retry="pinned.refetch()"
    >
      <div v-if="pin" class="pinned">
        <p class="pinned-label">
          {{ t('academic.replies.pinned') }}
        </p>
        <ReviewCard
          :key="pin.id"
          compact
          appendable
          :hide-target="!teaching"
          :review="pin"
          :focus-reply="focusReply"
        />
      </div>
    </AsyncState>
    <PagedState
      v-if="!pin || listed.length || feed.isError.value || term || teacher || course"
      :status="feed.isError.value ? 'error' : !activeFeed && feed.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(feed.error.value)"
      :count="listed.length"
      :next="activeFeed?.pages.at(-1)?.next_cursor ?? ''"
      :appending="feed.isFetchingNextPage.value"
      :append-error="feed.isFetchNextPageError.value"
      :empty-text="t(kind === 'mentor' ? 'academic.feed.emptyMentor' : 'academic.feed.empty')"
      @retry="feed.refetch()"
      @more="feed.fetchNextPage()"
    >
      <ul class="list">
        <li v-for="review in listed" :key="review.id">
          <ReviewCard compact :hide-target="!teaching" :review="review" />
        </li>
      </ul>
    </PagedState>
  </div>
</template>
<style scoped>
/* Read full-width cards in order of time or votes. */
.pinned { display: grid; gap: .375rem; }
.pinned-label { margin: 0; color: var(--accent); font-size: .8125rem; font-weight: 600; }
.feed-sort { display: inline-flex; align-items: center; gap: .5rem; white-space: nowrap; }
.resume-draft { justify-self: start; }
.feed-filters { flex-wrap: wrap; gap: .625rem 1rem; align-items: center; }
</style>
