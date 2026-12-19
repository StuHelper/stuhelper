<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Input, Tag } from 'ant-design-vue'
import { type Scope } from './scope'
const filter = defineModel<Scope>({ required: true })
const { t } = useI18n()
const fields = ['campus', 'module', 'group_id'] as const
const draft = reactive({ ...filter.value })
function apply() {
  for (const key of fields) draft[key] = draft[key].trim() || '*'
  filter.value = { ...draft }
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
