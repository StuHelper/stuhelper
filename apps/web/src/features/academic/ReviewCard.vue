<script setup lang="ts">
import AppSelect from '../../shared/ui/AppSelect.vue'
import GradeInput from './GradeInput.vue'
import RatingInput from './RatingInput.vue'
import ReadingGateModal from '../legal/ReadingGateModal.vue'
import QuickModeration from '../moderation/QuickModeration.vue'
import FavoriteButton from '../favorites/FavoriteButton.vue'
import ViolationSelect from '../moderation/ViolationSelect.vue'
import { Flag, MessageCircle, TriangleAlert } from 'lucide-vue-next'
import { computed, defineAsyncComponent, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import { useOverflow } from '../../shared/composables/overflow'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { levels, type Review } from './api'
import { subjectPath } from './paths'
import { assessmentMethods } from './assessment'
import { reviewLink, safeAvatar, stateTone, useAuthorName } from './presentation'
import RatingBands from './RatingBands.vue'
import ReviewVotes from './ReviewVotes.vue'
import EnrollmentBadge from './EnrollmentBadge.vue'
import { useReviewActions } from './reviewActions'
import type { TeacherDisclosureField } from './reviewDraft'
// The thread renders cards for its replies, so it is loaded on use to avoid an import cycle.
const ReviewThread = defineAsyncComponent(() => import('./ReviewThread.vue'))

const props = withDefaults(
  defineProps<{
    review: Review
    appendable?: boolean
    replyEnabled?: boolean
    hideTarget?: boolean
    compact?: boolean
    nested?: boolean
    focused?: boolean
    answers?: string
    focusReply?: string
  }>(),
  {
    appendable: false,
    replyEnabled: false,
    hideTarget: false,
    compact: false,
    nested: false,
    focused: false,
    answers: '',
    focusReply: undefined,
  },
)
const emit = defineEmits<{ updated: [review: Review]; removed: [id: string]; reply: [review: Review] }>()
const { t } = useI18n()
const format = useFormat()
const authorName = useAuthorName()
const {
  write,
  readingGateSlug,
  voting,
  vote,
  panel,
  confirming,
  reason,
  reasonText,
  reasonTooLong,
  reasonCounter,
  reasonCounterId,
  category,
  proposed, title, grade, assessment, gradeIncomplete, ratings, signed,
  appendBody,
  success,
  locked,
  error,
  editCountdownText,
  act,
  confirm,
  openPanel,
  submitTask,
} = useReviewActions(
  props,
  (review) => emit('updated', review),
  (id) => emit('removed', id),
)

const teacherNames = computed(() => props.review.teacher_names)
const method = computed(() =>
  assessmentMethods.find((method) => method === props.review.assessment_method),
)
const teacherText = computed(() =>
  teacherNames.value.length ? format.value.list(teacherNames.value) : t('academic.review.noTeacher'),
)
// The author's own grade or withdrawal, shown as entered.
const gradeText = computed(() => {
  const grade = props.review.grade
  if (!grade) return ''
  if (grade.scale === 'withdrawn') return t('academic.grade.withdrawnDisplay')
  const value =
    grade.scale === 'percent'
      ? format.value.number(grade.value)
      : t(`academic.grade.${grade.scale === 'five_level' ? 'five' : 'two'}.${grade.value}`)
  return t('academic.grade.display', { value })
})
const avatar = computed(() => safeAvatar(props.review.author?.avatar_url))
const isRoot = computed(() => !props.review.root_id)
const published = computed(() => props.review.state === 'published')
// In a list a long body is folded to a few lines. The control appears only when text is actually cut off.
const bodyElement = ref<HTMLElement>()
const expanded = ref(false)
const overflowing = useOverflow(bodyElement, {
  observe: () => props.compact,
  measure: () => !expanded.value,
})

// Votes show as one number: agreements minus disagreements, which can be negative.
const score = computed(() => props.review.upvotes - props.review.downvotes)
const disputed = computed(() => props.review.folded)
const disclosureKeys: Record<TeacherDisclosureField, string> = {
  real_name: 'academic.editor.disclosureFields.real_name',
  department: 'academic.editor.disclosureFields.department',
  gender: 'academic.editor.disclosureFields.gender',
  teacher: 'academic.editor.disclosureFields.teacher',
  organization: 'academic.editor.disclosureFields.organization',
}
const teacherDisclosureHint = computed(() => {
  if (!props.review.disclosures?.length) return ''
  const fields = format.value.list(
    props.review.disclosures.map((field) => t(disclosureKeys[field])),
  )
  return t('academic.editor.signedTeacherHint', { fields })
})
// In a list, replies are written in the card, opened only by its "reply" button.
const composing = ref(false)
</script>

<template>
  <article
    data-protected-content
    :data-review-card="review.reader_mark || ''"
    :id="`review-${review.id}`"
    class="card review"
    :class="{ reply: !isRoot && !nested, nested, focused, disputed }"
  >
    <!-- The title leads; under it, author, time, term and teachers share one line and wrap
         only when they do not fit. The corner holds the author's own state or the report action. -->
    <div v-if="review.reader_mark" class="review-mark" aria-hidden="true" dir="ltr">
      <span v-for="n in 6" :key="n">{{ review.reader_mark }}</span>
    </div>
    <header class="review-head">
      <img
        v-if="avatar"
        class="review-avatar"
        :src="avatar"
        alt=""
        width="32"
        height="32"
        loading="lazy"
        referrerpolicy="no-referrer"
      />
      <span v-else class="review-avatar" aria-hidden="true">{{ [...authorName(review)][0] }}</span>
      <div class="review-heading">
        <h3 v-if="review.title" class="review-title" dir="auto">
          <RouterLink :to="reviewLink(review)">
            {{ review.title }}
          </RouterLink>
        </h3>
        <p class="review-byline">
          <bdi class="review-name">{{ authorName(review) }}</bdi>
          <span v-if="review.is_anonymous" class="review-anonymous">{{ t('academic.author.badge') }}</span>
          <template v-if="review.parent_author && review.parent_id !== review.root_id">
            <span>{{ t('academic.review.reply') }}</span>
            <bdi>{{ review.parent_author.is_root_author ? t('academic.author.root') :
              review.parent_author.anonymous_label || review.parent_author.display_name || t('academic.author.unavailable') }}</bdi>
            <span v-if="review.parent_author.is_anonymous" class="review-anonymous">{{ t('academic.author.badge') }}</span>
          </template>
          <bdi v-if="review.teacher_department">{{ review.teacher_department }}</bdi>
          <bdi v-if="review.teacher_gender">{{ review.teacher_gender }}</bdi>
          <StatusTag v-if="review.show_teacher_badge" tone="info">
            {{ t(review.teacher_reply ? 'academic.review.officialTeacherReply' : 'academic.review.verifiedTeacher') }}
          </StatusTag>
          <StatusTag v-if="review.featured" tone="success">
            {{ t('academic.review.featured') }}
          </StatusTag>
          <EnrollmentBadge
            v-if="review.kind === 'course' && isRoot && review.enrollment_status"
            :status="review.enrollment_status"
            :verified="review.enrollment_verified"
          />
          <span v-if="answers && !review.parent_author" class="review-answers">
            {{ t('academic.replies.answers', { name: answers }) }}
          </span>
          <!-- Date, term and teacher are isolated pieces: each keeps its own direction (a Chinese name
               inside an Arabic page) and stays on one line, while the list may wrap between them.
               The separators are drawn by CSS so they follow the interface direction. -->
          <span class="subtle review-meta">
            <bdi v-if="review.published_at" class="meta-piece">
              <time :datetime="review.published_at">{{ format.dateTime(review.published_at) }}</time>
            </bdi>
            <bdi v-if="review.term_name" class="meta-piece">{{ review.term_name }}</bdi>
            <bdi
              v-if="hideTarget && review.kind === 'course' && isRoot"
              class="meta-piece"
              :class="{ long: teacherText.length > 12 }"
            >
              {{ teacherText }}
            </bdi>
          </span>
          <span v-if="review.assessment_method" class="review-meta">
            {{ method ? t(`academic.assessment.methods.${method}`) : review.assessment_method }}
          </span>
        </p>
      </div>
      <div class="review-corner">
        <QuickModeration module="reviews" :target="review" />
        <StatusTag v-if="review.mine" :tone="stateTone(review.state)">
          {{ t(`academic.state.${review.state}`) }}
        </StatusTag>
        <button
          v-else-if="published"
          class="btn btn-sm btn-ghost corner-action"
          type="button"
          :disabled="locked"
          :aria-expanded="panel === 'report'"
          @click="openPanel('report')"
        >
          <Flag aria-hidden="true" />
          <span>{{ t('academic.review.report') }}</span>
        </button>
      </div>
    </header>

    <p v-if="review.target_short_code && isRoot && !hideTarget" class="review-context small">
      <RouterLink :to="subjectPath(review.target_kind, review.target_short_code)">
        <bdi>{{ review.target_name }}</bdi>
      </RouterLink>
      <template v-if="review.kind === 'course'">
        ·
        <bdi>{{ teacherText }}</bdi>
      </template>
    </p>

    <p v-if="disputed" class="review-warning" role="note">
      <TriangleAlert aria-hidden="true" />
      {{ t('academic.review.lowScoreWarning') }}
    </p>

    <template v-if="!disputed || expanded">
      <p v-if="gradeText" class="review-grade small">
        {{ gradeText }}
      </p>
      <p
        ref="bodyElement"
        class="review-body prewrap ugc"
        dir="auto"
        :class="{ clamped: compact && !expanded }"
      >
        {{ review.body }}
      </p>
      <section v-for="item in review.appends" :key="item.id" class="review-followup">
        <span class="review-followup-label">{{ t('academic.followUp') }}</span>
        <p class="prewrap ugc review-append" dir="auto">
          {{ item.body }}
        </p>
        <small v-if="review.mine && item.state !== 'published'">
          {{ t(item.state === 'pending' ? 'academic.state.pending' : 'academic.state.deleted') }}
        </small>
      </section>
    </template>
    <form
      v-if="appendable && review.mine && isRoot && published && !editCountdownText"
      class="review-followup review-followup-form"
      @submit.prevent="act({ action: 'append', body: appendBody.trim() })"
    >
      <label class="review-followup-label" :for="`append-${review.id}`">
        {{ t('academic.followUp') }}
      </label>
      <textarea
        :id="`append-${review.id}`"
        v-model="appendBody"
        class="textarea"
        rows="2"
        maxlength="4000"
        required
        dir="auto"
        :disabled="locked"
      />
      <div class="review-followup-actions">
        <button type="submit" class="btn btn-sm btn-primary" :disabled="locked || !appendBody.trim()">
          {{ t('academic.submitFollowUp') }}
        </button>
      </div>
    </form>
    <button
      v-if="disputed || (compact && (overflowing || expanded))"
      class="review-more"
      type="button"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      {{ t(expanded ? 'academic.review.collapse' : 'academic.review.expand') }}
    </button>

    <!-- The ratings, replies and the author's own actions start the row; the vote sits at its end as one
         control: agree, the difference, disagree. Each button's name carries its own count. -->
    <footer class="review-foot">
      <RatingBands
        v-if="review.ratings"
        class="review-bands"
        :bands="levels(review.ratings).map((level) => ({ level, samples: 1, courses: 1 }))"
        inline
        :school-id="review.school_id"
        :samples="false"
        compact
      />
      <div class="row review-actions">
        <FavoriteButton v-if="published" kind="review" :id="review.id" />
        <button
          v-if="(replyEnabled || (compact && isRoot)) && published"
          class="btn btn-sm btn-ghost reply-action"
          type="button"
          :disabled="locked"
          @click="compact && isRoot ? (composing = true) : emit('reply', review)"
        >
          <MessageCircle aria-hidden="true" />
          {{ t('academic.review.reply') }}
          <span v-if="review.reply_count">{{ format.number(review.reply_count) }}</span>
        </button>
        <template v-if="review.mine && review.state === 'withdrawn' && review.can_republish">
          <button class="btn btn-sm" type="button" :disabled="locked" @click="openPanel('edit')">
            {{ t('academic.review.edit') }}
          </button>
          <button class="btn btn-sm btn-primary" type="button" :disabled="locked || !!panel" @click="act({ action: 'republish' })">
            {{ t('academic.review.republish') }}
          </button>
        </template>
        <template v-else-if="review.mine && ((published && editCountdownText) || review.state === 'pending')">
          <span v-if="editCountdownText" class="subtle mono">{{ editCountdownText }}</span>
          <button v-if="editCountdownText" class="btn btn-sm" type="button" :disabled="locked" @click="openPanel('edit')">
            {{ t('academic.review.edit') }}
          </button>
          <button
            class="btn btn-sm btn-danger"
            type="button"
            :disabled="locked"
            @click="confirming = true"
          >
            {{ t('academic.review.withdraw') }}
          </button>
        </template>
        <button
          v-else-if="review.mine && review.can_appeal"
          class="btn btn-sm"
          type="button"
          @click="openPanel('appeal')"
        >
          {{ t('me.appeal') }}
        </button>
        <template v-else-if="review.mine && published">
          <button class="btn btn-sm" type="button" :disabled="locked" @click="confirming = true">
            {{ t('academic.review.requestWithdrawal') }}
          </button>
          <button
            class="btn btn-sm btn-ghost"
            type="button"
            :disabled="locked"
            :aria-expanded="panel === 'edit_request'"
            @click="openPanel('edit_request')"
          >
            {{ t('academic.review.requestEdit') }}
          </button>
          <button
            class="btn btn-sm btn-ghost"
            type="button"
            :disabled="locked"
            :aria-expanded="panel === 'delete_request'"
            @click="openPanel('delete_request')"
          >
            {{ t('academic.review.requestDelete') }}
          </button>
        </template>
      </div>
      <ReviewVotes v-if="published" :review="review" :score="score" :locked="locked" @vote="vote" />
    </footer>

    <form v-if="panel" class="review-panel stack" @submit.prevent="submitTask()">
      <p class="small muted">
        {{
          panel === 'edit'
            ? t('academic.review.edit')
            : panel === 'appeal'
              ? t('me.appeal')
              : t(
                  panel === 'report'
                    ? 'academic.review.report'
                    : panel === 'edit_request'
                      ? 'academic.review.requestEdit'
                      : 'academic.review.requestDelete',
                )
        }}
      </p>
      <ViolationSelect v-if="panel === 'report'" v-model="category" :disabled="locked" />
      <div v-if="panel !== 'edit'" class="field">
        <label class="field">
          <span class="field-label">{{ t('academic.review.reason') }}</span>
          <textarea
            v-model="reason"
            class="textarea"
            rows="3"
            required
            :disabled="locked"
            :aria-invalid="reasonTooLong || undefined"
            :aria-describedby="reasonCounterId"
          />
        </label>
        <bdi :id="reasonCounterId" :class="reasonTooLong ? 'field-error' : 'field-hint'" dir="ltr">
          {{ reasonCounter }}
        </bdi>
      </div>
      <template v-if="panel === 'edit'">
        <label v-if="review.kind !== 'reply'" class="field">
          {{ t('academic.editor.title') }}
          <input v-model="title" class="input" maxlength="200" required :disabled="locked" />
        </label>
        <template v-if="review.kind === 'course'">
          <RatingInput v-model="ratings" :school-id="review.school_id" :disabled="locked" />
          <GradeInput v-model="grade" v-model:incomplete="gradeIncomplete" :disabled="locked" />
          <label class="field">
            {{ t('academic.assessment.title') }}
            <AppSelect v-model="assessment" class="select" :disabled="locked">
              <option value="">{{ t('common.notSpecified') }}</option>
              <option v-for="item in assessmentMethods" :key="item" :value="item">{{ t('academic.assessment.methods.' + item) }}</option>
            </AppSelect>
          </label>
        </template>
        <label v-if="!review.teacher_reply" class="check">
          <input v-model="signed" type="checkbox" :disabled="locked" />{{ t('academic.editor.signed') }}
        </label>
        <p v-if="!review.teacher_reply && signed && teacherDisclosureHint" class="field-hint">
          {{ teacherDisclosureHint }}
        </p>
      </template>
      <label v-if="panel === 'edit_request' || panel === 'edit'" class="field">
        <span class="field-label">{{ t('academic.review.proposedBody') }}</span>
        <textarea
          v-model="proposed"
          class="textarea"
          rows="8"
          maxlength="16000"
          required
          :disabled="locked"
        />
      </label>
      <div class="form-actions">
        <button
          class="btn btn-primary btn-sm"
          type="submit"
          :disabled="
            locked ||
            (panel === 'edit'
              ? !proposed.trim() || gradeIncomplete
              : !reasonText || reasonTooLong || (panel === 'report' && !category))
          "
        >
          {{ t(panel === 'edit' && review.state === 'withdrawn' ? 'common.save' : 'common.submit') }}
        </button>
        <button v-if="panel === 'edit' && review.can_republish" class="btn btn-sm" type="button"
          :disabled="locked || gradeIncomplete || !proposed.trim()" @click="submitTask(true)">
          {{ t('academic.review.republish') }}
        </button>
        <button class="btn btn-sm" type="button" :disabled="locked" @click="openPanel('')">
          {{ t('common.cancel') }}
        </button>
      </div>
    </form>

    <MutationNotice
      :busy="voting.isPending.value"
      :error="voting.error.value ? errorCode(voting.error.value) : ''"
      :uncertain="false"
    />
    <MutationNotice
      v-if="!confirming"
      :busy="write.isPending.value"
      :error="error"
      :uncertain="false"
      :success="success"
    />

    <ReviewThread
      v-if="compact && isRoot && published"
      :key="focusReply ?? ''"
      :root="review"
      :count="review.reply_count"
      :composing="composing"
      :focus-id="focusReply"
      @compose="composing = true"
      @close="composing = false"
    />
    <ReadingGateModal
      v-if="readingGateSlug"
      :open="true"
      :slug="readingGateSlug"
      @close="readingGateSlug = ''"
      @confirmed="readingGateSlug = ''; panel === 'edit' ? submitTask(true) : act({ action: 'republish' })"
    />
    <ConfirmDialog
      :open="confirming"
      :title="t('academic.review.withdraw')"
      :message="t(published && !editCountdownText ? 'academic.review.requestWithdrawalConfirm' : 'academic.review.withdrawConfirm')"
      :confirm-label="t('academic.review.withdraw')"
      danger
      :busy="write.isPending.value"
      :error="error"
      :uncertain="false"
      @confirm="confirm"
      @cancel="confirming = false"
    />
  </article>
</template>
<style scoped>
.review { position: relative; display: grid; gap: .625rem; min-width: 0; grid-template-columns: minmax(0, 1fr); }
.review { position: relative; }
.review-mark { position: absolute; inset: 0; display: grid; grid-template-columns: repeat(3, 1fr); place-items: center; overflow: hidden; pointer-events: none; user-select: none; opacity: .12; z-index: 1; }
.review:has(> [data-watermark-layer]) .review-mark,
.review:has(> .review-mark) .review.nested > .review-mark { display: none; }
.review-mark span { transform: rotate(-24deg); }
.review-anonymous { white-space: nowrap; border: 1px solid currentColor; border-radius: .35rem; padding-inline: .35rem; font-size: .75rem; }
.review.reply { box-shadow: none; background: color-mix(in srgb, var(--surface) 60%, transparent); }
.review-head { display: flex; align-items: flex-start; gap: .625rem; }
.review-avatar { flex: 0 0 32px; display: grid; place-items: center; width: 32px; height: 32px; border-radius: 50%; object-fit: cover; background: var(--fill-strong); color: var(--label-2); font-size: .875rem; font-weight: 600; }
.review-heading { display: grid; flex: 1; align-content: center; gap: .125rem; min-width: 0; min-height: 32px; }
.review-byline { display: flex; flex-wrap: wrap; align-items: center; gap: .25rem .5rem; min-width: 0; margin: 0; }
.review-name { font-size: .875rem; font-weight: 550; }
.review-title + .review-byline .review-name { color: var(--label-2); font-size: .8125rem; }
.review-meta { display: inline-flex; flex-wrap: wrap; align-items: baseline; column-gap: .3125rem; font-size: .8125rem; }
/* Short pieces such as a date or a two- or three-character name never break inside; long ones still may. */
.meta-piece { white-space: nowrap; }
.meta-piece:not(:last-child)::after { content: "·"; margin-inline-start: .3125rem; }
.meta-piece.long { white-space: normal; }
.review-corner { display: flex; flex: none; align-items: center; gap: .25rem; margin-block-start: -.125rem; margin-inline-end: -.375rem; }
.corner-action { min-height: 30px; padding-inline: .5rem; color: var(--label-3); font-size: .8125rem; }
.corner-action:hover { color: var(--label); }
.corner-action svg { width: 14px; height: 14px; }
.review-title { font-size: 1.125rem; font-weight: 650; letter-spacing: var(--tracking-title); }
.review-title a { color: inherit; }
.review-title a:hover { color: var(--accent); text-decoration: none; }
.review-context { color: var(--label-2); }
/* Long text reads at about 40 Chinese characters a line; the card and its action row stay full width. */
.review-body { max-inline-size: var(--reading); }
/* Follow-ups sit under the review body as a quiet indented block, like a postscript. */
.review-followup { display: grid; gap: .375rem; padding-inline-start: .875rem; border-inline-start: 2px solid var(--separator); }
.review-followup-label { color: var(--label-2); font-size: .75rem; font-weight: 600; letter-spacing: .02em; }
.review-followup .review-append { margin: 0; }
.review-followup-form { border-inline-start-color: color-mix(in srgb, var(--accent) 35%, transparent); }
.review-followup-form .textarea { inline-size: 100%; min-block-size: 4.5rem; resize: vertical; }
.review-followup-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: .5rem .75rem; }
.review-followup-actions p { flex: 1; min-inline-size: 12rem; margin: 0; }
/* A title is one short line: it keeps its own direction (dir="auto") but lines up with the
   interface's start edge beside the byline, so a Chinese title sits on the right in Arabic. */
.review-title { text-align: match-parent; }
.review-body.clamped { display: -webkit-box; overflow: hidden; -webkit-line-clamp: 5; line-clamp: 5; -webkit-box-orient: vertical; }
.review-more { justify-self: start; padding: 0; border: 0; background: none; color: var(--accent); font: inherit; font-size: .875rem; font-weight: 550; cursor: pointer; }
.review-more:hover { text-decoration: underline; text-underline-offset: .15em; }
.review-foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: .5rem; }
.review-actions { gap: .25rem .375rem; }
.review-actions:empty { display: none; }
.review-bands { flex: 1 1 24rem; min-width: 0; }
.review-actions .btn-ghost { padding-inline: .625rem; }
.review.disputed { opacity: .62; filter: saturate(.5); transition: opacity .2s, filter .2s; }
.review.disputed:hover, .review.disputed:focus-within { opacity: .92; filter: none; }
.review-warning { display: flex; align-items: center; gap: .375rem; margin: 0; color: var(--warning); font-size: .8125rem; font-weight: 550; }
.review-warning svg { flex: none; width: 14px; height: 14px; }
@media (max-width: 480px) { .corner-action span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; } }
.review.nested { gap: .375rem; padding: 0; border-radius: 0; background: none; box-shadow: none; }
.review.nested .review-head { gap: .5rem; }
.review.nested .review-avatar { flex-basis: 24px; width: 24px; height: 24px; font-size: .6875rem; }
.review.nested .review-heading { min-height: 24px; }
.review.nested .review-byline { gap: .125rem .375rem; }
.review.nested .review-name { font-size: .8125rem; }
.review.nested .review-meta { font-size: .75rem; }
.review.nested .review-body { padding-inline-start: 2rem; font-size: .875rem; line-height: 1.6; }
.review.nested { grid-template-columns: minmax(0, 1fr) auto; column-gap: .5rem; }
.review.nested > * { grid-column: 1 / -1; }
/* A reply keeps its reply button and vote on its name line, so each reply takes two lines. */
.review.nested > .review-head { grid-column: 1; grid-row: 1; }
.review.nested > .review-foot { grid-column: 2; grid-row: 1; flex-wrap: nowrap; align-self: start; }
.review.nested .corner-action span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
.review.nested .review-actions .btn { min-height: 26px; padding-inline: .375rem; font-size: .75rem; }
.review.nested .corner-action { min-height: 26px; }
/* The report flag and the reply button share one height and centre on the name line. */
.review.nested .review-head { align-items: center; }
.review.nested .review-corner { margin-block-start: 0; margin-inline-end: 0; }
.review.nested > .review-foot { align-self: center; }
.review.nested .review-actions .btn, .review.nested .corner-action { height: 26px; min-height: 26px; }
.review.focused { margin: -.375rem; padding: .375rem; border-radius: calc(var(--radius) - 4px); background: color-mix(in srgb, var(--accent-fill) 10%, transparent); }
.review-answers { color: var(--label-2); font-size: .75rem; }
.reply-action svg { width: 14px; height: 14px; }
/* On phones, shrink the avatar, text, padding and gaps. */
@media (max-width: 600px) {
  .review { gap: .5rem; }
  .review.card:not(.nested) { padding: .875rem 1rem; }
  .review:not(.nested) > .review-head > .review-avatar { display: none; }
  .review-byline { gap: .125rem .375rem; }
  .review-body.clamped { -webkit-line-clamp: 6; line-clamp: 6; }
  .review.nested .review-body { padding-inline-start: 0; }
  .review.nested .review-actions .btn { padding-inline: .25rem; }
  .review.nested > .review-head { grid-column: 1 / -1; }
  .review.nested > .review-foot { grid-column: 1 / -1; grid-row: auto; justify-content: flex-end; flex-wrap: wrap; }
  .review-name { font-size: .875rem; }
  .review-meta { font-size: .75rem; }
  .review-title { font-size: 1rem; }
  .review-body { font-size: .9375rem; line-height: 1.6; }
  .review-more { font-size: .8125rem; }
  .review-foot { gap: .375rem; }
  .review-actions .btn-ghost { min-height: 30px; padding-inline: .375rem; font-size: .8125rem; }
}
/* Touch screens: every vote, reply and report target is at least 40px tall, 44px where controls crowd,
   with 8px between groups. The real button grows rather than a pseudo-element, so neighbouring
   targets never overlap. A nested reply moves its actions to a second line, at the logical end. */
@media (pointer: coarse) {
  .review-foot { gap: .5rem; }
  .review-actions { gap: .5rem; }
  .review-actions .btn-ghost, .review.nested .review-actions .btn { height: auto; min-block-size: 40px; padding-inline: .625rem; }
  .corner-action, .review.nested .corner-action { height: auto; min-block-size: 44px; min-inline-size: 44px; }
  .review-more { min-block-size: 40px; padding-inline: .75rem; margin-inline-start: -.75rem; }
  .review.nested > .review-foot { grid-column: 1 / -1; grid-row: auto; justify-content: flex-end; }
}
.review-panel { padding: 1rem; border-radius: var(--radius); background: var(--fill); cursor: auto; }
.review-panel .input, .review-panel .textarea { background: var(--surface); }
</style>
