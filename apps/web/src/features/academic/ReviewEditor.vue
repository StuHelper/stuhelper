<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue'
import type { Review } from './api'
import { useReviewDraft, type ReviewEditorProps, type TeacherDisclosureField } from './reviewDraft'
import DraftConflict from './DraftConflict.vue'
import { useI18n } from 'vue-i18n'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ChoiceGroup from './ChoiceGroup.vue'
import GradeInput from './GradeInput.vue'
import RatingInput from './RatingInput.vue'
import ReadingGateModal from '../legal/ReadingGateModal.vue'
import { useWritingPresence } from './writing'
import { assessmentMethods } from './assessment'

const props = withDefaults(defineProps<ReviewEditorProps>(), {
  parentId: undefined,
  canTeacherReply: false,
  draft: undefined,
  initialTermId: undefined,
  initialTeacherIds: undefined,
  leaveQuery: undefined,
  inline: false,
  placeholder: undefined,
})
const emit = defineEmits<{ submitted: [result: Review]; cancel: [] }>()
// A full review form hides the shell's global write entries; an inline reply editor does not.
if (!props.inline && !props.parentId) useWritingPresence()
const { t } = useI18n()
const format = useFormat()
const {
  context,
  write,
  uncertain,
  retry,
  title,
  body,
  term,
  teachers,
  grade,
  assessmentMethod,
  enrollmentStatus,
  enrollmentPrefilled,
  enrollmentVerified,
  canClaimEnrolled,
  gradeIncomplete,
  signed,
  teacherReply,
  activeDisclosures,
  readingGateSlug,
  onReadingConfirmed,
  ratings,
  draftId,
  expires,
  success,
  latest,
  latestError,
  locked,
  error,
  termChoices,
  teacherChoices,
  teacherPlaceholder,
  canPublish,
  missing,
  remaining,
  submit,
  loadLatest,
  useLatest,
  keepMine,
  cancel,
} = useReviewDraft(
  props,
  (result) => emit('submitted', result),
  () => emit('cancel'),
)

const signature = computed(() => {
  const composer = context.data.value
  return composer && 'teacher_reply_signature' in composer ? composer.teacher_reply_signature : ''
})
const disclosureKeys: Record<TeacherDisclosureField, string> = {
  real_name: 'academic.editor.disclosureFields.real_name',
  department: 'academic.editor.disclosureFields.department',
  gender: 'academic.editor.disclosureFields.gender',
  teacher: 'academic.editor.disclosureFields.teacher',
  organization: 'academic.editor.disclosureFields.organization',
}
const signedHintText = computed(() => {
  if (!activeDisclosures.value.length) return t('academic.editor.signedHint')
  const fields = format.value.list(activeDisclosures.value.map((field) => t(disclosureKeys[field])))
  return t('academic.editor.signedTeacherHint', { fields })
})
const enrollmentChoices = computed(() => {
  const keys = canClaimEnrolled.value
    ? (['enrolled', 'not_enrolled', 'unknown'] as const)
    : (['not_enrolled', 'unknown'] as const)
  return keys.map((value) => ({ value, label: t(`academic.enrollment.status.${value}`) }))
})
const titleLimit = 200
const bodyLimit = 16000
// The counters sit under the fields and are not part of their labels, so each field keeps its plain name.
const formEl = ref<HTMLFormElement>()
const bodyField = ref<HTMLTextAreaElement>()
// An inline reply opens where the reader clicked, ready to type.
onMounted(() => {
  if (props.inline) bodyField.value?.focus({ preventScroll: true })
})
watch([error, uncertain], ([err, unc]) => {
  if (err || unc) {
    void nextTick(() => formEl.value?.scrollIntoView?.({ block: 'nearest' }))
  }
})
const titleId = useId()
const bodyId = useId()
const counter = (value: string, limit: number) =>
  `${format.value.number([...value].length)} / ${format.value.number(limit)}`
watch(
  () => props.parentId,
  () => {
    // Switching the reply target in a card keeps the text and returns to the field.
    if (props.inline) bodyField.value?.focus({ preventScroll: true })
  },
)
</script>

<template>
  <!-- An inline editor sits inside a review card (a reply under it): no card of its own,
       no heading, the text field first and the actions on one line. -->
  <form
    ref="formEl"
    class="editor stack"
    :class="inline ? 'inline' : 'card'"
    novalidate
    @submit.prevent="submit(false)"
  >
    <header v-if="!inline" class="editor-head">
      <h2>{{ t(`academic.editor.heading.${kind}`) }}</h2>
    </header>

    <AsyncState
      v-if="context.isError.value"
      status="error"
      :error="errorCode(context.error.value)"
      @retry="context.refetch()"
    />
    <p v-if="expires" class="notice notice-warning small">
      {{ remaining(expires) }}
    </p>

    <!-- One row per field: the name in a fixed column on the start side and the control
         beside it, in a fixed order. Rows keep their place while data loads, so nothing jumps.
         Narrow forms stack the name above the control. -->
    <fieldset class="editor-body" :disabled="locked">
      <template v-if="kind === 'course'">
        <div class="form-row">
          <span class="row-label" aria-hidden="true">{{ t('academic.editor.term') }}</span>
          <div class="row-control">
            <ChoiceGroup
              v-if="termChoices.length"
              v-model="term"
              hide-legend
              :label="t('academic.editor.term')"
              :options="termChoices"
              :disabled="locked"
              :limit="6"
              :more-label="t('academic.editor.moreTerms')"
            />
            <p v-else class="choice-placeholder" aria-live="polite">
              <span class="visually-hidden">{{ t('academic.editor.term') }}</span>
              {{
                t(
                  context.data.value
                    ? 'academic.editor.noTerms'
                    : context.isError.value
                      ? 'academic.editor.termsUnavailable'
                      : 'academic.editor.termsLoading',
                )
              }}
            </p>
          </div>
        </div>

        <div class="form-row">
          <span class="row-label" aria-hidden="true">{{ t('academic.editor.teacher') }}</span>
          <div class="row-control">
            <ChoiceGroup
              v-if="term && teacherChoices.length"
              v-model="teachers"
              multiple
              hide-legend
              :label="t('academic.editor.teacher')"
              :options="teacherChoices"
              :disabled="locked"
              :limit="12"
              :more-label="t('academic.editor.moreTeachers')"
            />
            <p v-else class="choice-placeholder" aria-live="polite">
              <span class="visually-hidden">{{ t('academic.editor.teacher') }}</span>
              {{ t(teacherPlaceholder) }}
            </p>
            <p class="field-hint">
              {{ t('academic.editor.teacherHint') }}
            </p>
          </div>
        </div>

        <div class="form-row">
          <span class="row-label" aria-hidden="true">{{ t('academic.editor.sections.ratings') }}</span>
          <div class="row-control">
            <RatingInput v-model="ratings" :school-id="schoolId" :disabled="locked" />
          </div>
        </div>
      </template>

      <div v-if="kind !== 'reply'" class="form-row">
        <label class="row-label" :for="titleId">{{ t('academic.editor.title') }}</label>
        <div class="row-control">
          <input
            :id="titleId"
            v-model="title"
            class="input"
            :maxlength="titleLimit"
            :placeholder="kind === 'course' ? t('academic.editor.titlePlaceholder') : undefined"
            required
          />
          <span class="counter" aria-hidden="true">{{ counter(title, titleLimit) }}</span>
        </div>
      </div>

      <div class="form-row">
        <label class="row-label" :for="bodyId">{{ t('academic.editor.body') }}</label>
        <div class="row-control">
          <textarea
            :id="bodyId"
            ref="bodyField"
            v-model="body"
            class="textarea"
            :placeholder="placeholder"
            :rows="kind === 'reply' ? (inline ? 3 : 4) : 10"
            :maxlength="bodyLimit"
            required
          />
          <div class="field-foot">
            <p v-if="kind === 'mentor'" class="field-hint">
              {{ t('academic.editor.templateHint') }}
            </p>
            <p v-else-if="kind === 'course'" class="field-hint">
              {{ t('academic.editor.courseTemplateHint') }} {{ t('academic.editor.courseWritingTip') }}
            </p>
            <span class="counter" aria-hidden="true">{{ counter(body, bodyLimit) }}</span>
          </div>
        </div>
      </div>

      <div v-if="kind === 'course'" class="form-row">
        <span class="row-label" aria-hidden="true">{{ t('academic.grade.label') }}</span>
        <div class="row-control">
          <GradeInput
            v-model="grade"
            v-model:incomplete="gradeIncomplete"
            hide-label
            :disabled="locked"
          />
        </div>
      </div>

      <label v-if="kind === 'course'" class="form-row">
        <span class="row-label">{{ t('academic.assessment.title') }}</span>
        <AppSelect
          :model-value="assessmentMethod"
          :disabled="locked"
          :aria-label="t('academic.assessment.title')"
          @update:model-value="
            assessmentMethod = assessmentMethods.find((method) => method === $event) ?? ''
          "
        >
          <option value="">
            {{ t('common.notSpecified') }}
          </option>
          <option v-for="method in assessmentMethods" :key="method" :value="method">
            {{ t(`academic.assessment.methods.${method}`) }}
          </option>
        </AppSelect>
      </label>

      <div v-if="kind === 'course'" class="form-row">
        <span class="row-label">{{ t('academic.enrollment.label') }}</span>
        <div class="row-control">
          <p v-if="enrollmentPrefilled" class="field-hint">
            {{ t('academic.enrollment.autoPrefilled') }}
          </p>
          <template v-if="enrollmentVerified">
            <p class="field-hint">
              <strong>{{ t(`academic.enrollment.status.${enrollmentStatus}`) }}</strong>
              · {{ t('academic.enrollment.verifiedHint') }}
            </p>
          </template>
          <template v-else>
            <ChoiceGroup
              :model-value="enrollmentStatus"
              hide-legend
              compact
              :label="t('academic.enrollment.label')"
              :options="enrollmentChoices"
              :disabled="locked"
              @update:model-value="
                enrollmentStatus =
                  $event === 'enrolled' || $event === 'not_enrolled' ? $event : 'unknown'
              "
            />
            <p class="field-hint">{{ t('academic.enrollment.hint') }}</p>
          </template>
        </div>
      </div>

      <div v-if="!inline && !teacherReply" class="form-row">
        <span class="row-label" aria-hidden="true">{{ t('academic.editor.sections.identity') }}</span>
        <div class="row-control">
          <label class="check switch">
            <input v-model="signed" type="checkbox" />
            <span>{{ t('academic.editor.signed') }}</span>
          </label>
          <p class="field-hint">
            {{ signedHintText }}
          </p>
        </div>
      </div>
    </fieldset>

    <MutationNotice
      :busy="write.isPending.value"
      :error="error"
      :uncertain="uncertain"
      @retry="retry"
      :success="success"
    />

    <DraftConflict
      v-if="error === 'conflict' && draftId"
      :latest="latest"
      :latest-error="latestError"
      @load="loadLatest"
      @restore="useLatest"
      @keep="keepMine"
    />

    <p v-if="missing.length && !locked" class="field-hint missing" aria-live="polite">
      {{ t('academic.editor.missing', { items: format.list(missing) }) }}
    </p>
    <div class="form-actions">
      <label
        v-if="inline && !teacherReply"
        class="check switch inline-identity"
        :title="signedHintText"
      >
        <input v-model="signed" :disabled="locked" type="checkbox" />
        <span>{{ t('academic.editor.signed') }}</span>
      </label>
      <span v-if="teacherReply" class="inline-identity small" dir="auto">
        {{ signature ? t('academic.editor.replySignature', { signature }) : t('academic.editor.officialTeacherReply') }}
      </span>
      <button
        class="btn btn-primary"
        type="submit"
        :disabled="!canPublish"
        :aria-busy="write.isPending.value || undefined"
      >
        {{ t('academic.editor.publish') }}
      </button>
      <button v-if="kind !== 'reply'" class="btn" type="button" :disabled="locked" @click="submit(true)">
        {{ t('academic.editor.saveDraft') }}
      </button>
      <button class="btn btn-ghost" type="button" :disabled="write.isPending.value" @click="cancel">
        {{ t('common.cancel') }}
      </button>
    </div>
    <p v-if="inline && !teacherReply && signed && activeDisclosures.length" class="small muted">
      {{ signedHintText }}
    </p>
    <ReadingGateModal
      v-if="readingGateSlug"
      :open="!!readingGateSlug"
      :slug="readingGateSlug"
      @close="readingGateSlug = ''"
      @confirmed="onReadingConfirmed"
    />
  </form>
</template>
<style scoped>
.editor-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: .25rem 1rem; }
.editor { container-type: inline-size; animation: reveal .45s var(--ease-out); }
.editor.card { box-shadow: var(--shadow-lift); }
.editor.inline { gap: .5rem; }
.editor.inline .form-row { grid-template-columns: minmax(0, 1fr); gap: .375rem; padding-block: .375rem; border: 0; }
.editor.inline .row-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
.editor.inline .textarea { min-height: 4.5rem; background: var(--surface); }
.editor.inline .form-actions { align-items: center; justify-content: flex-end; }
.inline-identity { overflow-wrap: anywhere; margin-inline-end: auto; font-size: .875rem; }
/* In a card the long hints stay out; the full editor keeps them. */
.editor.inline .missing, .editor.inline .row-control > .field-hint { display: none; }
.editor-body { display: grid; gap: 0; min-width: 0; margin: 0; padding: 0; border: 0; }
.form-row { display: grid; grid-template-columns: 6.5rem minmax(0, 1fr); align-items: start; gap: .5rem 1.25rem; padding-block: .875rem; }
.form-row + .form-row { border-block-start: .5px solid var(--separator); }
.form-row:first-child { padding-block-start: .25rem; }
.row-label { padding-block-start: .5rem; color: var(--label-2); font-size: .875rem; font-weight: 550; text-align: end; }
.row-control { display: grid; gap: .5rem; min-width: 0; }
.row-control > .counter { justify-self: end; margin-block-start: -.25rem; }
.field-foot { display: flex; align-items: flex-start; justify-content: space-between; gap: 1rem; }
.field-foot .counter { flex: none; padding-block-start: .125rem; }
.identity-fixed { padding-block-start: .5rem; }
/* The switch sits right after its text in a row, not at the far end of a wide form. */
.row-control > .check.switch { justify-self: start; min-height: 36px; }
/* Holds the height of one row of choices, so the list appearing does not move the form. */
.choice-placeholder { display: flex; align-items: center; min-height: 36px; margin: 0; color: var(--label-3); font-size: .875rem; }
@container (max-width: 36rem) {
  .form-row { grid-template-columns: minmax(0, 1fr); gap: .5rem; }
  .row-label { padding-block-start: 0; text-align: start; }
}
/* The full form keeps one reading column (label column + 46rem) instead of spanning a wide card,
   and its fields sit on the card's surface with a hairline edge rather than a heavy grey block. */
.editor:not(.inline) .editor-body { max-inline-size: calc(6.5rem + 1.25rem + var(--reading)); }
.editor:not(.inline) :is(.input, .textarea) { background: var(--surface); box-shadow: inset 0 0 0 1px var(--separator); }
.editor:not(.inline) :is(.input, .textarea):hover:not(:disabled) { background: var(--surface); box-shadow: inset 0 0 0 1px var(--fill-strong), inset 0 0 0 1px var(--separator); }
.editor:not(.inline) :is(.input, .textarea):focus { box-shadow: 0 0 0 1.5px var(--accent-fill), 0 0 0 5px var(--accent-soft); }
.editor:not(.inline) .input[aria-invalid="true"] { box-shadow: 0 0 0 1.5px var(--danger); }
/* Narrow: the count stays in the flow on its own short line at the end, and the hint takes the full width below. */
@container (max-width: 36rem) {
  .field-foot { flex-direction: column-reverse; gap: .25rem; }
  .field-foot .counter { align-self: flex-end; padding-block-start: 0; }
}
.field-head { display: flex; align-items: baseline; justify-content: space-between; gap: .75rem; }
.counter { color: var(--label-3); font-size: .75rem; font-variant-numeric: tabular-nums; font-weight: 400; }
.missing { margin-block-end: -.375rem; }
</style>
