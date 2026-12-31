<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, isUncertainMutation } from '@stuhelper/vue-core'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { askConfirm } from '../../shared/ui/confirm'
import AppSelect from '../../shared/ui/AppSelect.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import {
  isSafeOAuthRedirect,
  oauthGrantTypes,
  oauthScopes,
  useSaveDeveloperApp,
  type OAuthApp,
} from './api'

const props = defineProps<{ open: boolean; editTarget: OAuthApp | null }>()
const emit = defineEmits<{ close: []; saved: [app: OAuthApp, isEdit: boolean] }>()
const { t } = useI18n()

const saveApp = useSaveDeveloperApp()
const formEl = ref<HTMLFormElement>()
const redirects = ref<HTMLTextAreaElement>()
const invalid = ref('')
watch(saveApp.error, (error) => {
  if (!error) return
  const notice = formEl.value?.querySelector<HTMLElement>('[role="alert"]')
  if (notice) {
    notice.tabIndex = -1
    notice.focus({ preventScroll: true })
    notice.scrollIntoView?.({ block: 'center' })
  }
}, { flush: 'post' })
const uncertain = computed(
  () => Boolean(saveApp.error.value) && isUncertainMutation(saveApp.error.value),
)

const form = ref({
  name: '',
  description: '',
  homepage_url: '',
  client_type: 'confidential' as OAuthApp['client_type'],
  redirect_uris_text: '',
  allowed_scopes: ['profile:read', 'catalog:read'] as string[],
  grant_types: ['authorization_code', 'refresh_token'] as string[],
})

watch(
  () => [props.open, props.editTarget] as const,
  ([open, target]) => {
    if (!open) return
    invalid.value = ''
    saveApp.reset()
    form.value = target
      ? {
          name: target.name,
          description: target.description,
          homepage_url: target.homepage_url,
          client_type: target.client_type,
          redirect_uris_text: target.redirect_uris.join('\n'),
          allowed_scopes: [...target.allowed_scopes],
          grant_types: [...target.grant_types],
        }
      : {
          name: '',
          description: '',
          homepage_url: '',
          client_type: 'confidential',
          redirect_uris_text: '',
          allowed_scopes: ['profile:read', 'catalog:read'],
          grant_types: ['authorization_code', 'refresh_token'],
        }
  },
  { immediate: true },
)

const redirectLabel = computed(() => form.value.client_type === 'public'
  ? t('openPlatform.fields.redirectUris')
  : t('openPlatform.fields.confidentialRedirectUris'),
)

watch(
  () => form.value.client_type,
  (next) => {
    invalid.value = ''
    if (next === 'public') {
      form.value.grant_types = form.value.grant_types.filter((g) => g !== 'client_credentials')
    }
  },
)

function toggleList(list: string[], value: string) {
  const idx = list.indexOf(value)
  if (idx >= 0) list.splice(idx, 1)
  else list.push(value)
}

async function close() {
  if (saveApp.isPending.value) return
  if (uncertain.value && !(await askConfirm(t('common.leaveUncertain')))) return
  saveApp.reset()
  emit('close')
}

const onSaved = (app: OAuthApp) => emit('saved', app, Boolean(props.editTarget))

function submit() {
  if (saveApp.isPending.value || uncertain.value) return
  if (!form.value.allowed_scopes.length || !form.value.grant_types.length) return
  const redirect_uris = form.value.redirect_uris_text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
  const grants = form.value.grant_types
  const scopes = form.value.allowed_scopes
  const code = grants.includes('authorization_code')
  invalid.value = ''
  if ((code && !redirect_uris.length) || redirect_uris.length > 10 ||
    redirect_uris.some(uri => !isSafeOAuthRedirect(uri, form.value.client_type)) || new Set(redirect_uris).size !== redirect_uris.length) {
    invalid.value = redirectLabel.value
    redirects.value?.focus()
    redirects.value?.scrollIntoView?.({ block: 'center' })
    return
  }
  if ((!code && grants.includes('refresh_token')) ||
    (scopes.includes('offline_access') && !grants.includes('refresh_token')) ||
    (!code && scopes.some(scope => ['profile:read', 'schedule:read', 'offline_access'].includes(scope)))) {
    invalid.value = [t('openPlatform.fields.allowedScopes'), t('openPlatform.fields.grantTypes')].join(' · ')
    return
  }
  if (props.editTarget) {
    saveApp.mutate(
      {
        kind: 'update',
        id: props.editTarget.id,
        body: {
          expected_revision: props.editTarget.revision,
          name: form.value.name.trim(),
          description: form.value.description.trim(),
          homepage_url: form.value.homepage_url.trim(),
          redirect_uris,
          allowed_scopes: [...form.value.allowed_scopes],
          grant_types: [...form.value.grant_types],
        },
      },
      { onSuccess: onSaved },
    )
    return
  }
  saveApp.mutate(
    {
      kind: 'create',
      body: {
        name: form.value.name.trim(),
        description: form.value.description.trim() || undefined,
        homepage_url: form.value.homepage_url.trim() || undefined,
        client_type: form.value.client_type,
        redirect_uris,
        allowed_scopes: [...form.value.allowed_scopes],
        grant_types: [...form.value.grant_types],
      },
    },
    { onSuccess: onSaved },
  )
}

function retry() {
  const vars = saveApp.variables.value
  if (vars && !saveApp.isPending.value) saveApp.mutate(vars, { onSuccess: onSaved })
}
</script>

<template>
  <SheetDialog
    :open="open"
    :title="editTarget ? t('openPlatform.developers.editApp') : t('openPlatform.developers.createApp')"
    @close="close"
  >
    <form ref="formEl" class="op-form-stack" @submit.prevent="submit">
      <MutationNotice
        :busy="saveApp.isPending.value"
        :error="saveApp.error.value ? errorCode(saveApp.error.value) : ''"
        :uncertain="uncertain"
        @retry="retry"
      />
      <fieldset class="op-form-stack" :disabled="saveApp.isPending.value || uncertain">
        <label class="field">
          <span>{{ t('openPlatform.fields.name') }}</span>
          <input v-model="form.name" class="input" type="text" required minlength="2" maxlength="80" />
        </label>
        <label class="field">
          <span>{{ t('openPlatform.fields.description') }}</span>
          <textarea v-model="form.description" class="input" rows="2" maxlength="500" />
        </label>
        <label class="field">
          <span>{{ t('openPlatform.fields.homepageUrl') }}</span>
          <input
            v-model="form.homepage_url"
            class="input"
            type="url" dir="ltr"
            maxlength="512"
            placeholder="https://example.org"
          />
        </label>
        <label v-if="!editTarget" class="field">
          <span>{{ t('openPlatform.fields.clientType') }}</span>
          <AppSelect v-model="form.client_type" :disabled="saveApp.isPending.value || uncertain">
            <option value="confidential">{{ t('openPlatform.clientTypes.confidential') }}</option>
            <option value="public">{{ t('openPlatform.clientTypes.public') }}</option>
          </AppSelect>
        </label>
        <label class="field">
          <span>{{ redirectLabel }}</span>
          <textarea
            ref="redirects" dir="ltr"
            v-model="form.redirect_uris_text"
            class="input"
            rows="3"
            placeholder="https://app.example.org/callback"
          />
        </label>
        <fieldset class="field">
          <legend>{{ t('openPlatform.fields.allowedScopes') }}</legend>
          <div class="op-check-list">
            <label v-for="sc in oauthScopes" :key="sc" class="op-check-row">
              <input
                type="checkbox"
                :checked="form.allowed_scopes.includes(sc)"
                @change="toggleList(form.allowed_scopes, sc)"
              />
              <span>{{ t('openPlatform.scopes.' + sc) }}</span>
            </label>
          </div>
        </fieldset>
        <fieldset class="field">
          <legend>{{ t('openPlatform.fields.grantTypes') }}</legend>
          <div class="op-check-list">
            <label v-for="gt in oauthGrantTypes" :key="gt" class="op-check-row">
              <input
                type="checkbox"
                :checked="form.grant_types.includes(gt)"
                :disabled="form.client_type === 'public' && gt === 'client_credentials'"
                @change="toggleList(form.grant_types, gt)"
              />
              <span>{{ t('openPlatform.grantTypes.' + gt) }}</span>
            </label>
          </div>
        </fieldset>
      </fieldset>
      <p v-if="invalid" class="notice notice-error" role="alert">{{ t('error.invalid') }} · {{ invalid }}</p>
      <div class="op-actions">
        <button
          class="btn btn-primary"
          type="submit"
          :disabled="
            saveApp.isPending.value ||
            uncertain ||
            !form.allowed_scopes.length ||
            !form.grant_types.length
          "
        >
          {{ editTarget ? t('common.submit') : t('openPlatform.developers.createApp') }}
        </button>
      </div>
    </form>
  </SheetDialog>
</template>
