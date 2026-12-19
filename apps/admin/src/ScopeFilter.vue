<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Input, Tag } from 'ant-design-vue'
import { type Scope } from './scope'
const filter = defineModel<Scope>({ required: true })
const emit = defineEmits<{ 'update:dirty': [boolean] }>()
const { t } = useI18n()
const fields = ['campus', 'module', 'group_id'] as const
const draft = reactive({
  campus: filter.value.campus,
  module: filter.value.module,
  group_id: filter.value.group_id,
})
watch(filter, (next) => {
  for (const key of fields) draft[key] = next[key]
})
const dirty = computed(() =>
  fields.some((key) => (draft[key].trim() || '*') !== filter.value[key]),
)
watch(dirty, (value) => emit('update:dirty', value), { immediate: true })
function apply() {
  for (const key of fields) draft[key] = draft[key].trim() || '*'
  filter.value = {
    school: filter.value.school,
    campus: draft.campus,
    module: draft.module,
    group_id: draft.group_id,
  }
}
</script>
<template>
  <form class="row filters" @submit.prevent="apply">
    <Tag color="blue">{{ t('scope.school') }} · {{ filter.school }}</Tag>
    <label v-for="field of fields" :key="field">
      {{ t('scope.' + field) }}
      <Input v-model:value="draft[field]" :name="field" :maxlength="100" />
    </label>
    <Button html-type="submit">{{ t('scope.apply') }}</Button>
  </form>
</template>
