<script setup lang="ts">
import { Alert, Button } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { HttpError } from '@stuhelper/client-core'
import { useErrorText } from '@stuhelper/vue-core'
defineProps<{ error: unknown; read?: boolean; canReload?: boolean }>()
defineEmits<{ reload: [] }>()
const { t } = useI18n()
const errorText = useErrorText()
</script>
<template>
  <Alert v-if="error" type="error" show-icon :message="errorText(error)">
    <template #action>
      <Button
        v-if="read || (canReload && error instanceof HttpError && error.status === 409)"
        size="small"
        @click="$emit('reload')"
      >
        {{ t(read ? 'catalog.retry' : 'catalog.reload') }}
      </Button>
    </template>
  </Alert>
</template>
