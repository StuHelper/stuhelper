<script setup lang="ts">
import { Input } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useRuntime } from '@stuhelper/vue-core'
const { t } = useI18n()
const { principal } = useRuntime()
const reason = defineModel<string>()
</script>
<template>
  <label class="grid min-w-0 gap-1 text-sm text-muted-foreground">
    {{ t('policies.reason') }} ·
    {{ principal?.is_super_admin ? t('common.optional') : t('common.required') }}
    <Input
      v-model:value="reason"
      name="reason"
      :maxlength="500"
      :required="!principal?.is_super_admin"
      :pattern="principal?.is_super_admin ? undefined : '.*\\S.*'"
      :placeholder="t('policies.reason')"
    />
  </label>
</template>
