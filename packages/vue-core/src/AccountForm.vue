<script setup lang="ts">
import { computed, onDeactivated, ref, useId, watch, type Component } from 'vue'
import { HttpError } from '@stuhelper/client-core'
import { useErrorText } from './index'
import { useI18n } from 'vue-i18n'
const props = defineProps<{ busy: boolean; error: unknown; inputComponent?: Component }>()
const emit = defineEmits<{ login: [{ username: string; password: string }]; clearError: [] }>()
const { t, te } = useI18n()
const username = ref(''),
  password = ref('')
const visible = ref(false)
const field = ref<HTMLElement>()
const id = useId()
const errorText = useErrorText()
const invalidCredentials = computed(() =>
  props.error instanceof HttpError && props.error.status === 401 &&
  ['unauthorized', 'invalid_credentials'].includes(props.error.code),
)
const visibilityKey = computed(() => visible.value ? 'common.hidePassword' : 'common.showPassword')
const retryKey = computed(() => te('common.retry') ? 'common.retry' : 'page.common.retry')
const credentialsKey = 'auth.invalidCredentials'
let submitted = false
watch(() => props.error, error => {
  if (!submitted || !error) return
  submitted = false
  if (invalidCredentials.value) field.value?.querySelector('input')?.focus()
}, { flush: 'post' })
onDeactivated(() => {
  submitted = false
  visible.value = false
  password.value = ''
})
function update(field: 'username' | 'password', event: Event) {
  const value = (event.target as HTMLInputElement).value
  if (field === 'username') username.value = value
  else password.value = value
  emit('clearError')
}
function submit() {
  if (props.busy) return
  submitted = true
  visible.value = false
  emit('login', { username: username.value, password: password.value })
  password.value = ''
}
</script>
<template>
  <form class="login stack" @submit.prevent="submit">
    <label class="field">
      <span class="field-label">{{ t('auth.username') }}</span>
      <component
        :is="inputComponent ?? 'input'"
        class="input"
        :value="username"
        name="username"
        autocomplete="username"
        required
        @input="update('username', $event)"
      />
    </label>
    <div ref="field" class="field">
      <label :for="id" class="field-label">{{ t('auth.password') }}</label>
      <div class="password-row">
        <component
          :is="inputComponent ?? 'input'"
          :id="id"
          class="input"
          :value="password"
          name="password"
          :type="visible ? 'text' : 'password'"
          autocomplete="current-password"
          :aria-invalid="invalidCredentials || undefined"
          :aria-describedby="error ? id + '-error' : undefined"
          required
          @input="update('password', $event)"
        />
        <button
          class="btn password-toggle"
          type="button"
          :aria-controls="id"
          :aria-pressed="visible"
          :aria-label="te(visibilityKey) ? t(visibilityKey) : t('auth.password')"
          :disabled="busy"
          @click="visible = !visible"
        >
          <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor"
            stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <path d="M2 12Q12 -4 22 12Q12 28 2 12Z" />
            <circle cx="12" cy="12" r="3" />
            <path v-if="visible" d="M3 3L21 21" />
          </svg>
        </button>
      </div>
    </div>
    <p v-if="error" :id="id + '-error'" role="alert" class="login-error">
      <template v-if="invalidCredentials">
        <template v-if="te(credentialsKey)">{{ t(credentialsKey) }}</template>
        <template v-else>{{ t('error.invalid') }} · {{ t('auth.username') }} / {{ t('auth.password') }} · {{ t(retryKey) }}</template>
      </template>
      <template v-else>{{ errorText(error) }}</template>
    </p>
    <slot name="submit">
      <button class="btn btn-primary" type="submit" :disabled="busy">{{ t('auth.login') }}</button>
    </slot>
  </form>
</template>
<style scoped>
.password-row { display: flex; align-items: center; gap: .375rem; }
.password-row .input { flex: 1; min-width: 0; }
.password-toggle {
  display: grid;
  place-items: center;
  flex: none;
  min-width: 44px;
  min-height: 44px;
  padding: 0;
  color: inherit;
  background: transparent;
  border: 0;
  cursor: pointer;
}
.login-error { color: var(--danger-label, var(--danger)); font-weight: 500; }
</style>
