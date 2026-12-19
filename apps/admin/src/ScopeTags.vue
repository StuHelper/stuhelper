<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Tag } from 'ant-design-vue'
import { dimensions, type Scope } from './scope'
defineProps<{ scope: Scope }>()
const { t } = useI18n()
</script>
<template>
  <div class="row tags">
    <Tag v-for="field in dimensions" :key="field">
      {{ t('scope.' + field) }} · {{ scope[field] }}
    </Tag>
  </div>
</template>
