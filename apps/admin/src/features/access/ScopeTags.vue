<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Tag } from 'ant-design-vue'
import { dimensions, type Scope } from '../../shared/scope'
defineProps<{ scope: Scope }>()
const { t } = useI18n()
</script>
<template>
  <div class="tags flex flex-wrap gap-1.5">
    <Tag
      class="m-0! whitespace-normal! [overflow-wrap:anywhere]"
      v-for="field in dimensions"
      :key="field"
    >
      {{ t('scope.' + field) }} · {{ scope[field] }}
    </Tag>
  </div>
</template>
