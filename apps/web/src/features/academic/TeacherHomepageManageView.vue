<script setup lang="ts">
import { Plus, Trash2, Upload } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { errorCode, useErrorText, useFormat } from '@stuhelper/vue-core'
import { useLeaveGuard } from '../../shared/composables/leave'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { useUploadSession } from '../../shared/composables/upload'
import AppSelect from '../../shared/ui/AppSelect.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { useMeLinks } from '../account/links'
import MeLayout from '../account/MeLayout.vue'
import { useDetail } from './api'
import { teacherPath } from './paths'
import {
  useTeacherHomepage,
  useMyTeacherHomepageRequests,
  useTeacherHomepageMutations,
  type HomepageFieldRule,
} from './scheduleApi'

type SelectorField = HomepageFieldRule['field']['field']
const editableFields: readonly SelectorField[] = [
  'name',
  'position',
  'education',
  'degree',
  'discipline',
  'email',
  'phone',
  'office_location',
  'hire_date',
  'biography',
  'research',
]

const route = useRoute()
const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const links = useMeLinks()
const campus = computed(() => links.value.find((item) => item.to === '/me/campus'))
const code = computed(() => String(route.params.code))
const detail = useDetail('teacher', () => code.value)
const schoolSlug = computed(() => detail.data.value?.school.slug)
const homepage = useTeacherHomepage(() => schoolSlug.value, () => code.value, () => false)
const canManage = computed(() => homepage.data.value?.can_manage)
const failed = computed(() => detail.error.value ? detail : homepage)
const requestsQuery = useMyTeacherHomepageRequests(
  () => canManage.value ? schoolSlug.value : undefined,
  () => code.value,
)

const kind = ref<'correction' | 'supplement' | 'hide'>('correction')
const rules = ref<{ field: SelectorField; hidden: boolean; text: string }[]>([
  { field: 'position', hidden: false, text: '' },
])
const photoAssetId = ref('')
const uploading = ref(false)
const uploadError = ref('')
const reason = ref('')
const note = ref('')
const submitSuccess = ref('')
const submitError = ref('')

const uploader = useUploadSession()
const { submitRequest } = useTeacherHomepageMutations()

function reset() {
  reason.value = note.value = photoAssetId.value = uploadError.value = ''
  kind.value = 'correction'
  rules.value = [{ field: 'position', hidden: false, text: '' }]
}
watch([code, () => route.query.school], () => {
  uploader.cancel()
  uploading.value = false
  submitRequest.reset()
  reset()
  submitSuccess.value = submitError.value = ''
}, { flush: 'sync' })
useLeaveGuard(() => reason.value || note.value || photoAssetId.value || uploading.value ||
  submitRequest.isPending.value || rules.value.some((rule) => rule.hidden || rule.text)
  ? t('common.leaveUnsaved') : '', { query: ['school'] })

function addRule() {
  rules.value.push({ field: 'office_location', hidden: false, text: '' })
}
function removeRule(index: number) {
  rules.value.splice(index, 1)
}

async function onPickPhoto(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !schoolSlug.value || uploading.value || submitRequest.isPending.value) return
  const targetSchool = schoolSlug.value
  const targetCode = code.value
  uploadError.value = ''
  uploading.value = true
  try {
    uploader.start()
    const uploaded = await uploader.upload(
      targetSchool,
      file,
      { purpose: 'teacher_homepage_image', filename: file.name, declared_size: file.size },
      () => {},
    )
    if (schoolSlug.value === targetSchool && code.value === targetCode && uploaded.asset_id) {
      photoAssetId.value = uploaded.asset_id
    }
  } catch (err) {
    if (schoolSlug.value === targetSchool && code.value === targetCode) uploadError.value = errorText(err)
  } finally {
    if (schoolSlug.value === targetSchool && code.value === targetCode) uploading.value = false
  }
}

async function onSubmit() {
  if (!schoolSlug.value || !reason.value.trim() || uploading.value || submitRequest.isPending.value) return
  const targetSchool = schoolSlug.value
  const targetCode = code.value
  submitError.value = ''
  submitSuccess.value = ''
  const builtRules: HomepageFieldRule[] =
    kind.value === 'hide'
      ? []
      : rules.value
          .filter((r) => r.hidden || r.text.trim())
          .map((r) => ({
            field: { field: r.field },
            hidden: r.hidden,
            ...(r.hidden || !r.text.trim() ? {} : { override: { text: r.text.trim() } }),
          }))
  if ((kind.value !== 'hide' && !builtRules.length && !photoAssetId.value) ||
    new Set(builtRules.map((item) => item.field.field)).size !== builtRules.length) {
    submitError.value = 'invalid'
    return
  }
  try {
    await submitRequest.mutateAsync({
      school: targetSchool,
      shortCode: targetCode,
      body: {
        kind: kind.value,
        rules: builtRules.length ? builtRules : undefined,
        photo_asset_id: kind.value === 'hide' ? undefined : photoAssetId.value || undefined,
        reason: reason.value.trim(),
        note: note.value.trim() || undefined,
      },
    })
    if (schoolSlug.value !== targetSchool || code.value !== targetCode) return
    submitSuccess.value = t('teacherHomepage.requestSubmitted')
    reset()
  } catch (err) {
    if (schoolSlug.value === targetSchool && code.value === targetCode) submitError.value = errorCode(err)
  }
}
</script>

<template>
  <MeLayout
    :title="t('teacherHomepage.manageTitle')"
    :description="canManage ? t('teacherHomepage.manageIntro') : ''"
    :back="teacherPath(code)"
    :back-label="detail.teacher.value?.name || t('academic.teacher')"
  >
    <AsyncState
      :status="failed.error.value ? 'error' : homepage.data.value ? 'ready' : 'loading'"
      :error="errorCode(failed.error.value)"
      @retry="failed.refetch()"
    >
      <section v-if="!canManage" class="card stack" role="status">
        <p>{{ t('teacherHomepage.bindingRequired') }}</p>
        <div class="row">
          <RouterLink class="btn" :to="teacherPath(code)">{{ t('common.back') }}</RouterLink>
          <RouterLink v-if="campus" class="btn btn-primary" :to="{ path: campus.to, query: { school: schoolSlug } }">
            {{ t(campus.label) }}
          </RouterLink>
          <RouterLink v-else class="btn btn-primary" to="/me">{{ t('me.title') }}</RouterLink>
        </div>
      </section>
      <form v-else class="card stack" @submit.prevent="onSubmit">
        <fieldset class="stack fields" :disabled="submitRequest.isPending.value">
        <div class="field">
          <span class="field-label">{{ t('teacherHomepage.requestKind') }}</span>
          <AppSelect
            :model-value="kind"
            :aria-label="t('teacherHomepage.requestKind')"
            @update:model-value="kind = ($event as 'correction' | 'supplement' | 'hide')"
          >
            <option value="correction">{{ t('teacherHomepage.kinds.correction') }}</option>
            <option value="supplement">{{ t('teacherHomepage.kinds.supplement') }}</option>
            <option value="hide">{{ t('teacherHomepage.kinds.hide') }}</option>
          </AppSelect>
        </div>

        <template v-if="kind !== 'hide'">
          <div class="stack-sm">
            <div class="rules-head">
              <span class="field-label">{{ t('teacherHomepage.fieldTarget') }}</span>
              <button type="button" class="btn btn-sm" @click="addRule">
                <Plus aria-hidden="true" />
                {{ t('teacherHomepage.addRule') }}
              </button>
            </div>
            <div v-for="(rule, index) in rules" :key="index" class="rule-row">
              <AppSelect
                :model-value="rule.field"
                :aria-label="t('teacherHomepage.fieldTarget')"
                @update:model-value="rule.field = ($event as SelectorField)"
              >
                <option v-for="f in editableFields" :key="f" :value="f">
                  {{ t(`teacherHomepage.fields.${f}`) }}
                </option>
              </AppSelect>
              <label class="check">
                <input v-model="rule.hidden" type="checkbox" />
                <span>{{ t('teacherHomepage.fieldHide') }}</span>
              </label>
              <input
                v-if="!rule.hidden"
                v-model="rule.text"
                class="input"
                :placeholder="t('teacherHomepage.fieldOverride')"
              />
              <button
                type="button"
                class="btn btn-sm btn-ghost"
                :aria-label="t('teacherHomepage.removeRule')"
                @click="removeRule(index)"
              >
                <Trash2 aria-hidden="true" />
              </button>
            </div>
          </div>

          <div class="field">
            <label class="btn btn-sm upload-btn">
              <Upload aria-hidden="true" />
              {{ t('teacherHomepage.uploadPhoto') }}
              <input
                type="file"
                accept="image/jpeg,image/png"
                class="visually-hidden"
                :disabled="uploading"
                @change="onPickPhoto"
              />
            </label>
            <p v-if="photoAssetId" class="small notice notice-success">
              {{ t('teacherHomepage.photoUploaded') }}
            </p>
            <p v-if="uploadError" class="small notice notice-danger">{{ uploadError }}</p>
          </div>
        </template>

        <label class="field">
          <span class="field-label">{{ t('teacherHomepage.reason') }}</span>
          <textarea v-model="reason" class="textarea" rows="3" maxlength="500" required />
        </label>

        <label class="field">
          <span class="field-label">{{ t('teacherHomepage.note') }}</span>
          <textarea v-model="note" class="textarea" rows="2" maxlength="1000" />
        </label>

        </fieldset>
        <MutationNotice
          :busy="submitRequest.isPending.value || uploading"
          :error="submitError"
          :uncertain="false"
          :success="submitSuccess"
        />

        <div class="form-actions">
          <button
            type="submit"
            class="btn btn-primary"
            :disabled="!reason.trim() || submitRequest.isPending.value || uploading"
          >
            {{ t('teacherHomepage.submitRequest') }}
          </button>
        </div>
      </form>

      <section v-if="canManage" class="card stack-sm">
        <h2>{{ t('teacherHomepage.myRequests') }}</h2>
        <ErrorNotice v-if="requestsQuery.error.value" :code="errorCode(requestsQuery.error.value)" @retry="requestsQuery.refetch()" />
        <p v-else-if="!(requestsQuery.data.value?.length)" class="subtle">
          {{ t('teacherHomepage.noRequests') }}
        </p>
        <ul v-else class="req-list">
          <li v-for="req in requestsQuery.data.value" :key="req.id" class="req-item">
            <div class="req-head">
              <strong>{{ t(`teacherHomepage.kinds.${req.payload.kind}`) }}</strong>
              <StatusTag
                :tone="
                  req.state === 'waiting'
                    ? 'warning'
                    : req.decision_action === 'approve'
                      ? 'success'
                      : 'neutral'
                "
              >
                {{ t(`teacherHomepage.requestStates.${req.state}`) }}
              </StatusTag>
              <span class="subtle small">{{ format.dateTime(req.created_at) }}</span>
            </div>
            <p class="small">{{ req.reason }}</p>
            <p v-if="req.decision_reason" class="small muted">{{ req.decision_reason }}</p>
          </li>
        </ul>
      </section>
    </AsyncState>
  </MeLayout>
</template>

<style scoped>
.fields { min-width: 0; margin: 0; padding: 0; border: 0; }
.rules-head { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.rule-row { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.rule-row .input { flex: 1 1 12rem; }
.upload-btn { width: fit-content; cursor: pointer; }
.req-list { display: grid; gap: .5rem; margin: 0; padding: 0; list-style: none; }
.req-item { padding: .625rem .75rem; border: 1px solid var(--separator); border-radius: var(--radius-sm); display: grid; gap: .25rem; }
.req-head { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
</style>
