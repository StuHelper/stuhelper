<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { GraduationCap, Pencil, Trash2 } from 'lucide-vue-next'
import { errorCode, useErrorText, useFormat, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { useToast } from '../../shared/ui/toast'

const props = defineProps<{ school: string; code: string }>()
const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const toast = useToast()
const { client, sessionEpoch } = useRuntime()

const query = useScopedQuery(
  'course-teacher-notes',
  async (api) =>
    (
      await api().GET('/api/v1/schools/{school}/courses/{short_code}/teacher-notes', {
        params: { path: { school: props.school, short_code: props.code } },
      })
    ).data!,
  () => [props.school, props.code],
)

const editing = ref(false)
const assessment = ref('')
const referencesText = ref('')
const officeHours = ref('')

const save = useScopedMutation<{
  assessment?: string
  references_text?: string
  office_hours?: string
}>(async (http, body) => {
  const epoch = sessionEpoch.value
  await http.api().PUT('/api/v1/schools/{school}/courses/{short_code}/teacher-notes', {
    params: { path: { school: props.school, short_code: props.code } },
    body,
  })
  await client.invalidateQueries({ queryKey: ['course-teacher-notes', epoch] })
})

const remove = useScopedMutation<void>(async (http) => {
  const epoch = sessionEpoch.value
  await http.api().DELETE('/api/v1/schools/{school}/courses/{short_code}/teacher-notes', {
    params: { path: { school: props.school, short_code: props.code } },
  })
  await client.invalidateQueries({ queryKey: ['course-teacher-notes', epoch] })
})

function openEdit() {
  const mine = query.data.value?.items.find((n) => n.mine)
  assessment.value = mine?.assessment ?? ''
  referencesText.value = mine?.references_text ?? ''
  officeHours.value = mine?.office_hours ?? ''
  save.reset()
  editing.value = true
}

function submit() {
  if (save.isPending.value || remove.isPending.value) return
  save.mutate(
    {
      assessment: assessment.value.trim() || undefined,
      references_text: referencesText.value.trim() || undefined,
      office_hours: officeHours.value.trim() || undefined,
    },
    {
      onSuccess: () => {
        editing.value = false
        toast(t('academic.teacherNotes.saved'))
      },
    },
  )
}

function deleteMine() {
  if (remove.isPending.value || save.isPending.value) return
  remove.mutate(undefined, {
    onSuccess: () => {
      editing.value = false
      toast(t('academic.teacherNotes.deleted'))
    },
  })
}

watch(() => [props.school, props.code], () => {
  editing.value = false
})
</script>

<template>
  <ErrorNotice v-if="query.error.value && !query.data.value" :code="errorCode(query.error.value)" @retry="query.refetch()" />
  <section
    v-if="query.data.value && (query.data.value.items.length || query.data.value.can_edit)"
    class="card stack teacher-notes"
    aria-labelledby="teacher-notes-heading"
  >
    <div class="row-between">
      <h2 id="teacher-notes-heading" class="d-title row">
        <GraduationCap :size="18" aria-hidden="true" />
        {{ t('academic.teacherNotes.title') }}
      </h2>
      <button
        v-if="query.data.value.can_edit"
        class="btn btn-sm"
        type="button"
        @click="openEdit"
      >
        <Pencil :size="14" aria-hidden="true" />
        {{ t('academic.teacherNotes.edit') }}
      </button>
    </div>

    <ErrorNotice
      v-if="query.error.value"
      :code="errorCode(query.error.value)"
      @retry="query.refetch()"
    />
    <p v-else-if="!query.data.value.items.length" class="subtle small">
      {{ t('academic.teacherNotes.empty') }}
    </p>
    <ul v-else class="stack notes-list">
      <li v-for="note in query.data.value.items" :key="note.id" class="note-item stack-sm">
        <div class="row-between small">
          <strong>{{ note.teacher_name }}</strong>
          <time class="subtle" :datetime="note.updated_at">
            {{ format.dateTime(note.updated_at) }}
          </time>
        </div>
        <div v-if="note.assessment" class="small">
          <span class="subtle">{{ t('academic.teacherNotes.assessment') }}:</span>
          <p class="prewrap" dir="auto">{{ note.assessment }}</p>
        </div>
        <div v-if="note.references_text" class="small">
          <span class="subtle">{{ t('academic.teacherNotes.references') }}:</span>
          <p class="prewrap" dir="auto">{{ note.references_text }}</p>
        </div>
        <div v-if="note.office_hours" class="small">
          <span class="subtle">{{ t('academic.teacherNotes.officeHours') }}:</span>
          <p class="prewrap" dir="auto">{{ note.office_hours }}</p>
        </div>
      </li>
    </ul>

    <SheetDialog
      :open="editing"
      :title="t('academic.teacherNotes.edit')"
      @close="!save.isPending.value && !remove.isPending.value && (editing = false)"
    >
      <form class="stack" @submit.prevent="submit">
        <label class="field">
          <span class="field-label">{{ t('academic.teacherNotes.assessment') }}</span>
          <textarea v-model="assessment" class="textarea" rows="3" maxlength="2000" />
        </label>
        <label class="field">
          <span class="field-label">{{ t('academic.teacherNotes.references') }}</span>
          <textarea v-model="referencesText" class="textarea" rows="3" maxlength="2000" />
        </label>
        <label class="field">
          <span class="field-label">{{ t('academic.teacherNotes.officeHours') }}</span>
          <textarea v-model="officeHours" class="textarea" rows="2" maxlength="2000" />
        </label>
        <p v-if="save.error.value || remove.error.value" class="notice notice-error" role="alert">
          {{ errorText(save.error.value ?? remove.error.value) }}
        </p>
        <div class="form-actions">
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="
              save.isPending.value || remove.isPending.value ||
              (!assessment.trim() && !referencesText.trim() && !officeHours.trim())
            "
          >
            {{ t('common.save') }}
          </button>
          <button
            v-if="query.data.value?.items.some((n) => n.mine)"
            class="btn btn-danger"
            type="button"
            :disabled="remove.isPending.value || save.isPending.value"
            @click="deleteMine"
          >
            <Trash2 :size="14" aria-hidden="true" />
            {{ t('common.delete') }}
          </button>
        </div>
      </form>
    </SheetDialog>
  </section>
</template>

<style scoped>
.notes-list { list-style: none; padding: 0; margin: 0; }
.note-item { padding: 0.75rem; border-radius: var(--radius-sm); background: var(--fill); }
.note-item p { margin: 0.125rem 0 0; }
</style>
