<script setup lang="ts">
import { ref } from 'vue'
import { errorKey } from './index'
import { useI18n } from 'vue-i18n'
const props = defineProps<{ busy: boolean; error: unknown }>()
const emit = defineEmits<{ login: [{ username: string; password: string }] }>()
const { t } = useI18n()
const username = ref(''),
  password = ref('')
function submit() {
  if (props.busy) return
  emit('login', { username: username.value, password: password.value })
  password.value = ''
}
</script>
<template>
  <form class="login" @submit.prevent="submit">
    <label
      >{{ t('auth.username')
      }}<input v-model="username" name="username" autocomplete="username" required
    /></label>
    <label
      >{{ t('auth.password')
      }}<input
        v-model="password"
        name="password"
        type="password"
        autocomplete="current-password"
        required
    /></label>
    <p v-if="error" role="alert">{{ t(errorKey(error)) }}</p>
    <button type="submit" :disabled="busy">{{ t('auth.login') }}</button>
  </form>
</template>
<style scoped>
.login,
label {
  display: grid;
  gap: 0.5rem;
}
.login {
  gap: 1rem;
}
input {
  width: 100%;
  min-width: 0;
  background: #fff;
  color: #192749;
  border: 1px solid #c9d3e5;
  border-radius: 10px;
  padding: 10px 12px;
  font: inherit;
}
button {
  cursor: pointer;
  color: white;
  background: #344cca;
  border: 0;
  border-radius: 10px;
  padding: 12px;
  font-weight: 600;
}
[role='alert'] {
  color: #ab2845;
}
</style>
