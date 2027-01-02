<script setup lang="ts">
import { Input, InputNumber, Select, Switch } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import NumericDraft from '../../shared/ui/NumericDraft.vue'
import type { Policy } from './api'

defineProps<{ desc: Policy; current: unknown; error: string; disabled: boolean }>()
type Selection = string | string[]
type Numeric = number | null
const draft = defineModel<unknown>()
function setField(key: string, value: unknown) {
  draft.value = { ...(draft.value as Record<string, unknown>), [key]: value }
}
const { t, te } = useI18n()
const label = (value: string) => (te('policies.' + value) ? t('policies.' + value) : value)
</script>
<template>
  <div class="flex min-w-0 flex-wrap items-start gap-2">
    <div v-if="desc.kind === 'record'" class="grid gap-3">
      <label v-for="field in desc.fields" :key="field.key" class="flex flex-wrap items-center gap-2">
        {{ t(field.title) }}
        <PolicyValueInput
          :desc="{ ...desc, ...field, fields: undefined }"
          :model-value="(draft as Record<string, unknown>)[field.key]"
          :current="(current as Record<string, unknown>)[field.key]"
          :disabled="disabled" :error="error"
          @update:model-value="setField(field.key, $event)" />
      </label>
    </div>
    <InputNumber v-else-if="desc.kind === 'number'" :value="draft as number" :min="desc.min" :max="desc.max"
      :step="0.1" :aria-label="t(desc.title)" :disabled="disabled" @update:value="draft = $event" />
    <Switch
      v-else-if="desc.kind === 'bool'"
      :checked="Boolean(draft)"
      :disabled="disabled"
      :aria-label="t(desc.title)"
      :checked-children="t('policies.enabled')"
      :un-checked-children="t('policies.disabled')"
      @change="draft = Boolean($event)"
    />
    <Select
      v-else-if="desc.kind === 'enum' || desc.kind === 'list'"
      :mode="desc.kind === 'list' ? 'multiple' : undefined"
      :value="draft as Selection"
      class="w-52 max-w-full"
      :disabled="disabled"
      :aria-label="t(desc.title)"
      :options="desc.choices?.map((value) => ({ label: label(value), value }))"
      @change="draft = $event"
    />
    <NumericDraft
      v-else-if="desc.kind === 'int'"
      :before="current as number"
      :value="draft as Numeric"
      :minimum="desc.min"
      :maximum="desc.max"
      :invalid="!!error"
      :disabled="disabled"
      :aria-label="t(desc.title)"
      class="w-36 max-w-full"
      @update:value="draft = $event"
    />
    <Input
      v-else
      :value="String(draft ?? '')"
      :aria-label="t(desc.title)"
      :disabled="disabled"
      class="w-64 max-w-full"
      @update:value="draft = $event"
    />
    <span
      v-if="desc.min !== undefined || desc.max !== undefined"
      class="text-xs text-muted-foreground"
    >
      {{ t('policyCenter.boundsHint', { min: desc.min ?? '-∞', max: desc.max ?? '∞' }) }}
    </span>
  </div>
</template>
