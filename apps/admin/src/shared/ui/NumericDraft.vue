<script setup lang="ts">
import { InputNumber } from 'ant-design-vue';
import { computed, useId } from 'vue';
import { useI18n } from 'vue-i18n';
import NumberChange from './NumberChange.vue';

defineOptions({ inheritAttrs: false });
const props = defineProps<{
  before: number | null | undefined;
  value?: number | null;
  minimum?: number;
  maximum?: number;
  decimal?: boolean;
  optional?: boolean;
  invalid?: boolean;
  ariaDescribedby?: string;
}>();
const emit = defineEmits<{ 'update:value': [value: number | null] }>();
const { t } = useI18n();
const hintId = useId();
const error = computed(() => {
  const { value, minimum, maximum } = props;
  if (value == null && props.optional) return '';
  if (value == null || !Number.isFinite(value) || (!props.decimal && !Number.isSafeInteger(value))) {
    return t(props.decimal ? 'policyCenter.errors.invalidInput' : 'policyCenter.errors.invalidInteger');
  }
  if ((minimum !== undefined && value < minimum) || (maximum !== undefined && value > maximum)) {
    return t('policyCenter.errors.outOfBounds', { min: minimum ?? '-∞', max: maximum ?? '∞' });
  }
  return props.invalid ? t('policyCenter.errors.invalidInput') : '';
});
const changed = computed(() => (props.before ?? null) !== (props.value ?? null));
const describedBy = computed(() => [props.ariaDescribedby, (error.value || changed.value) && hintId].filter(Boolean).join(' ') || undefined);
</script>

<template>
  <div class="min-w-0">
    <InputNumber
      v-bind="$attrs"
      :value="value ?? undefined"
      :formatter="(number) => String(number ?? '')"
      :aria-valuemin="minimum"
      :aria-valuemax="maximum"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      @update:value="emit('update:value', typeof $event === 'number' ? $event : null)"
    />
    <span v-if="error" :id="hintId" role="status" class="text-destructive mt-1 block break-words text-xs">{{ error }}</span>
    <NumberChange v-else :id="hintId" :before="before" :after="value" />
  </div>
</template>
