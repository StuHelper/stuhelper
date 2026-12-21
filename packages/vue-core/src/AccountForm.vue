<script setup lang="ts">
import { ref, type Component } from 'vue'
import { useErrorText } from './index'
import { useI18n } from 'vue-i18n'
const props = defineProps<{ busy: boolean; error: unknown; inputComponent?: Component }>()
const emit = defineEmits<{ login: [{ username: string; password: string }]; clearError: [] }>()
const { t } = useI18n()
const username = ref(''),
  password = ref('')
function update(field: 'username' | 'password', event: Event) {
  const value = (event.target as HTMLInputElement).value
  if (field === 'username') username.value = value
  else password.value = value
  emit('clearError')
}
function submit() {
  if (props.busy) return
  emit('login', { username: username.value, password: password.value })
  password.value = ''
}
const errorText = useErrorText()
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
    <label class="field">
      <span class="field-label">{{ t('auth.password') }}</span>
      <component
        :is="inputComponent ?? 'input'"
        class="input"
        :value="password"
        name="password"
        type="password"
        autocomplete="current-password"
        required
        @input="update('password', $event)"
      />
    </label>
    <p v-if="error" role="alert">{{ errorText(error) }}</p>
    <slot name="submit">
      <button class="btn btn-primary" type="submit" :disabled="busy">{{ t('auth.login') }}</button>
    </slot>
  </form>
</template>
