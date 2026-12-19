<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AutoComplete } from 'ant-design-vue'
import { useRuntime, useSchoolScope } from '@stuhelper/vue-core'

const { t } = useI18n()
const { principal } = useRuntime()
const route = useRoute()
const school = useSchoolScope()
const input = ref(school.value)
const options = computed(() => {
  const granted = principal.value?.grants.map((g) => g.school).filter((id) => id !== '*')
  return [...new Set(granted)].map((value) => ({ value }))
})
const canClear = computed(
  () =>
    !!principal.value?.is_super_admin ||
    !!principal.value?.grants.some(
      (g) => g.permission === route.meta.permission && g.school === '*',
    ),
)
watch(school, (value) => {
  input.value = value
})
function apply(value: unknown) {
  const code = typeof value === 'string' ? value.trim() : ''
  if (!code && !canClear.value) {
    input.value = school.value
    return
  }
  school.value = code
  input.value = code === '*' ? '' : code
}
</script>
<template>
  <form
    class="school"
    data-testid="school"
    :title="t('shell.switch')"
    @submit.prevent="apply(input)"
  >
    <label for="school-code" class="visually-hidden">{{ t('scope.school') }}</label>
    <AutoComplete
      id="school-code"
      v-model:value="input"
      size="small"
      :allow-clear="canClear"
      :filter-option="true"
      :default-active-first-option="false"
      :options="options"
      :placeholder="t('scope.global')"
      @blur="input = school"
      @select="apply"
      @clear="apply('')"
    />
  </form>
</template>
