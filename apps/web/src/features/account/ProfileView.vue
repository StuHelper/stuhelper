<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Eye, Trash2, Upload } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { languageName } from '@stuhelper/i18n'
import { useFormat, useErrorText, errorKey, errorCode, useRuntime } from '@stuhelper/vue-core'
import { useLeaveGuard } from '../../shared/composables/leave'
import { useUploadSession } from '../../shared/composables/upload'
import AppSelect from '../../shared/ui/AppSelect.vue'
import { useSchools } from '../../shared/school'
import AsyncState from '../../shared/ui/AsyncState.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import PublicProfileView from './PublicProfileView.vue'
import ProfileAvatar from './ProfileAvatar.vue'
import MeLayout from './MeLayout.vue'
import { useProfileEditor } from './api'

const { t } = useI18n()
const format = useFormat()
const { locales } = useRuntime()
const { data: schools } = useSchools()
const previewOpen = ref(false)
const {
  activeProfile,
  draft,
  error,
  busy,
  dirty,
  submitProfile,
  usernameTaken,
  save,
  privacySave,
  avatarSave,
  privacy,
  refetch,
} = useProfileEditor()
const uploader = useUploadSession()
const avatarUploading = ref(false)
const avatarUploadError = ref('')
async function onAvatarPick(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  avatarUploadError.value = ''
  avatarUploading.value = true
  try {
    uploader.start()
    const uploaded = await uploader.upload(
      '',
      file,
      { purpose: 'profile_avatar', filename: file.name, declared_size: file.size },
      () => {},
    )
    if (uploaded.asset_id) {
      await avatarSave.mutateAsync({ avatar_asset_id: uploaded.asset_id })
    }
  } catch (err) {
    avatarUploadError.value = errorText(err)
  } finally {
    avatarUploading.value = false
  }
}
const manualSchool = ref(false)
watch([() => save.isSuccess.value, () => activeProfile.value?.preferred_school], ([ok]) => {
  if (ok) manualSchool.value = false
})
const selectedSchool = computed(() =>
  manualSchool.value
    ? ''
    : (schools.value?.find((school) => school.slug === draft.preferred_school)?.slug ?? ''),
)
function chooseSchool(slug: string) {
  save.reset()
  manualSchool.value = !slug
  draft.preferred_school = slug
}
useLeaveGuard(() => (dirty.value || busy.value ? t('common.leaveUnsaved') : ''))
const message = computed(() => {
  const key = errorKey(save.error.value)
  if (save.variables.value?.username) {
    if (key === 'error.rate_limited') return t('profile.cooldown')
    if (key === 'error.conflict' && usernameTaken.value) return t('profile.taken')
  }
  return errorText(key)
})
const saveBeforePublishing = computed(() =>
  !activeProfile.value?.privacy_settings.show_bio && draft.bio !== activeProfile.value?.bio,
)
function togglePrivacy(key: (typeof privacy)[number], event: Event) {
  const input = event.target as HTMLInputElement
  const checked = input.checked
  // Show only the server-confirmed setting, including when a write fails.
  input.checked = !checked
  privacySave.mutate({ [key]: checked })
}
const errorText = useErrorText()
</script>

<template>
  <MeLayout :title="t('profile.title')" :description="t('profile.description')">
    <AsyncState
      :status="activeProfile ? 'ready' : error ? 'error' : 'loading'"
      :error="errorCode(error)"
      @retry="refetch()"
    >
      <form class="stack-lg profile-form" v-if="activeProfile" @submit.prevent="submitProfile">
        <fieldset class="profile-fields stack-lg" :disabled="busy">
          <section class="card stack" @input="save.reset()">
            <div class="row-between">
              <p class="subtle">
                {{ dirty ? t('profile.previewSavedOnly') : t('profile.previewHint') }}
              </p>
              <button class="btn btn-sm" type="button" @click="previewOpen = true">
                <Eye aria-hidden="true" />
                {{ t('profile.preview') }}
              </button>
            </div>
            <RouterLink :to="'/@' + activeProfile.username">
              <bdi dir="ltr">@{{ activeProfile.username }}</bdi>
            </RouterLink>
            <label class="field">
              <span class="field-label">{{ t('auth.username') }}</span>
              <input
                class="input"
                v-model.trim="draft.username"
                dir="ltr"
                name="username"
                required
                pattern="[a-z][a-z0-9_]{2,31}"
              />
            </label>
            <small v-if="activeProfile.username_changed_at">
              {{
                t('profile.changed', {
                  time: format.dateTime(activeProfile.username_changed_at),
                })
              }}
            </small>
            <label class="field">
              <span class="field-label">{{ t('profile.name') }}</span>
              <input
                class="input"
                v-model.trim="draft.display_name"
                name="display_name"
                maxlength="80"
                required
              />
            </label>
            <div v-if="activeProfile.display_name_review_state" class="row small">
              <StatusTag
                :tone="activeProfile.display_name_review_state === 'pending' ? 'warning' : 'danger'"
              >
                {{ t('profile.reviewState.' + activeProfile.display_name_review_state) }}
              </StatusTag>
              <span v-if="activeProfile.pending_display_name" class="subtle">
                {{ activeProfile.pending_display_name }}
              </span>
            </div>
            <div class="field stack-sm">
              <span class="field-label">{{ t('profile.avatarUpload') }}</span>
              <div class="row">
                <ProfileAvatar
                  :nickname="activeProfile.display_name"
                  :src="activeProfile.avatar_url"
                />
                <label class="btn btn-sm">
                  <Upload :size="14" aria-hidden="true" />
                  {{ t('profile.uploadAvatar') }}
                  <input
                    type="file"
                    class="visually-hidden"
                    data-testid="avatar-file-input"
                    accept="image/png,image/jpeg,image/webp,image/gif"
                    :disabled="busy || avatarUploading"
                    @change="onAvatarPick"
                  />
                </label>
                <button
                  v-if="activeProfile.avatar_url || activeProfile.avatar_asset_id || activeProfile.pending_avatar_asset_id"
                  class="btn btn-sm btn-ghost"
                  type="button"
                  :disabled="busy || avatarUploading"
                  @click="avatarSave.mutate({ clear_avatar: true })"
                >
                  <Trash2 :size="14" aria-hidden="true" />
                  {{ t('profile.clearAvatar') }}
                </button>
              </div>
              <div v-if="activeProfile.avatar_review_state" class="row small">
                <StatusTag
                  :tone="activeProfile.avatar_review_state === 'pending' ? 'warning' : 'danger'"
                >
                  {{ t('profile.reviewState.' + activeProfile.avatar_review_state) }}
                </StatusTag>
              </div>
              <p v-if="avatarUploadError" class="notice notice-error small" role="alert">
                {{ avatarUploadError }}
              </p>
              <p v-else-if="avatarSave.error.value" class="notice notice-error small" role="alert">
                {{ errorText(avatarSave.error.value) }}
              </p>
            </div>
            <label class="field">
              <span class="field-label">{{ t('profile.avatar') }}</span>
              <input
                class="input"
                v-model.trim="draft.avatar_url"
                type="url"
                name="avatar_url"
                dir="ltr"
                pattern="https://.+"
                maxlength="1024"
                placeholder="https://"
              />
            </label>
            <label class="field">
              <span class="field-label">{{ t('profile.bio') }}</span>
              <textarea class="textarea" v-model="draft.bio" rows="3" name="bio" maxlength="500" />
            </label>
            <label class="field">
              <span class="field-label">{{ t('profile.school') }}</span>
              <AppSelect
                class="select"
                :model-value="selectedSchool"
                :aria-label="t('profile.school')"
                @update:model-value="chooseSchool"
              >
                <option value="">{{ t('profile.otherSchool') }}</option>
                <option v-for="school in schools" :key="school.slug" :value="school.slug">
                  {{ school.name }}
                </option>
              </AppSelect>
            </label>
            <label v-if="schools && !selectedSchool" class="field">
              <span class="field-label">{{ t('profile.otherSchool') }}</span>
              <input
                class="input"
                v-model.trim="draft.preferred_school"
                name="preferred_school"
                @input="manualSchool = true"
                maxlength="100"
              />
            </label>
            <label class="field">
              <span class="field-label">{{ t('profile.locale') }}</span>
              <AppSelect
                class="select"
                v-model="draft.preferred_locale"
                name="preferred_locale"
                @update:model-value="save.reset()"
              >
                <option v-for="lang of locales" :key="lang" :value="lang" :lang="lang">
                  {{ languageName(lang) }}
                </option>
              </AppSelect>
            </label>
            <p v-if="save.isSuccess.value && !dirty" role="status">
              {{ t('profile.saved') }}
            </p>
          </section>
          <section class="section" id="privacy" aria-labelledby="profile-public">
            <h2 id="profile-public" class="d-title">
              {{ t('profile.privacy') }}
            </h2>
            <p class="muted small">
              {{ t('profile.visibilityHint') }}
            </p>
            <div class="card stack">
              <label v-for="key in privacy" :key="key" class="check switch">
                <input
                  type="checkbox"
                  role="switch"
                  :data-testid="key"
                  :disabled="key === 'show_bio' && saveBeforePublishing"
                  :checked="activeProfile.privacy_settings[key]"
                  :aria-checked="activeProfile.privacy_settings[key]"
                  :data-state="activeProfile.privacy_settings[key] ? 'checked' : 'unchecked'"
                  @change="togglePrivacy(key, $event)"
                />
                <span>
                  {{ t('profile.' + key) }}
                  <small v-if="key === 'show_bio' && saveBeforePublishing" class="subtle bio-hint">
                    {{ t('profile.saveBioFirst') }}
                  </small>
                </span>
              </label>
              <p v-if="privacySave.isSuccess.value && !dirty && !save.isSuccess.value" role="status">{{ t('profile.saved') }}</p>
              <p v-if="privacySave.error.value" role="alert">
                {{ errorText(privacySave.error.value) }}
              </p>
            </div>
          </section>
        </fieldset>
        <p v-if="save.error.value" class="notice notice-warning" role="alert">{{ message }}</p>
        <div class="form-actions save">
          <button class="btn btn-primary" type="submit" :disabled="!dirty || busy">
            {{ t('profile.save') }}
          </button>
          <span v-if="dirty" class="subtle">{{ t('profile.unsaved') }}</span>
        </div>
      </form>
    </AsyncState>

    <SheetDialog
      :open="previewOpen"
      :title="t('profile.previewTitle')"
      :description="t('profile.previewDescription')"
      @close="previewOpen = false"
    >
      <PublicProfileView
        v-if="previewOpen && activeProfile"
        :username="activeProfile.username"
        preview
      />
    </SheetDialog>
  </MeLayout>
</template>
<style scoped>
.bio-hint { display: block; }
.profile-form .visually-hidden { inset-inline-start: 0; max-inline-size: 1px; }
.profile-form :deep(.app-control) { min-inline-size: 0; max-inline-size: 100%; }
.profile-fields { min-inline-size: 0; border: 0; margin: 0; padding: 0; }
@media (max-width: 760px) {
  /* Keep the actions in flow. A sticky action would cover whichever field is underneath. */
  .profile-form { padding-block-end: calc(var(--tab-height) + var(--safe-bottom) + 1rem); }
  .profile-form :is(input, textarea, button) { scroll-margin-block: calc(var(--nav-height) + 1rem) calc(var(--tab-height) + var(--safe-bottom) + 1rem); }
  .save { padding-block: .5rem; }
}
</style>
