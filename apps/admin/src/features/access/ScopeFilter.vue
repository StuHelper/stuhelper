<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Input, Tag } from 'ant-design-vue'
import { filterFields as fields, type Scope } from '../../shared/scope'
const filter = defineModel<Scope>({ required: true })
const emit = defineEmits<{ 'update:dirty': [boolean] }>()
const { t } = useI18n()
const draft = reactive({
  campus: filter.value.campus,
  module: filter.value.module,
  group_id: filter.value.group_id,
})
watch(
  () => [filter.value.school, filter.value.campus, filter.value.module, filter.value.group_id],
  ([, campus, module, group_id]) => {
    draft.campus = campus
    draft.module = module
    draft.group_id = group_id
  },
)
const dirty = computed(() => fields.some((key) => (draft[key].trim() || '*') !== filter.value[key]))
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
  <form
    class="scope-filter grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-4"
    @submit.prevent="apply"
  >
    <Tag class="col-span-full m-0! w-fit max-w-full whitespace-normal! [overflow-wrap:anywhere]" color="blue"
      >{{ t('scope.school') }} · {{ filter.school }}</Tag
    >
    <label
      class="grid min-w-0 gap-1 text-muted-foreground"
      v-for="field of fields"
      :key="field"
    >
      {{ t('scope.' + field) }}
      <Input v-model:value="draft[field]" :name="field" :maxlength="100" />
    </label>
    <Button class="w-full" html-type="submit">{{ t('scope.apply') }}</Button>
  </form>
</template>
