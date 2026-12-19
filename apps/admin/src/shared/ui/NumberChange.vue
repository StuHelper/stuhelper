<script setup lang="ts">
import { useI18n } from 'vue-i18n';

defineProps<{
  before?: string | number | null;
  after?: string | number | null;
}>();
const { t } = useI18n();
function display(value: string | number | null | undefined) {
  return value == null || value === '' ? t('page.common.notProvided') : value;
}
</script>

<template>
  <span
    v-if="(before ?? '') !== (after ?? '')"
    role="status"
    class="text-muted-foreground mt-1 block break-words text-xs"
  >
    {{ t('policyCenter.diffModal.before') }} <bdi>{{ display(before) }}</bdi>
    · {{ t('policyCenter.diffModal.after') }} <bdi>{{ display(after) }}</bdi>
  </span>
</template>
