<script setup lang="ts">
import { Alert, Button, Skeleton } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useErrorText } from '@stuhelper/vue-core'

defineProps<{ error: unknown }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
const errorText = useErrorText()
</script>
<template>
  <Alert v-if="error" type="error" show-icon role="alert" :message="errorText(error)">
    <template #action>
      <Button size="small" @click="$emit('retry')">{{ t('page.common.reloadCampus') }}</Button>
    </template>
  </Alert>
  <Skeleton v-else active :paragraph="{ rows: 2 }" />
</template>
