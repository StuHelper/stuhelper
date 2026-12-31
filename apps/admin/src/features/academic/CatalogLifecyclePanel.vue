<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Form, FormItem, Space, Popconfirm } from 'ant-design-vue'
import { useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import { updateLifecycle, type Schema, type Entry, type Kind } from './api'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import CatalogAlert from './CatalogAlert.vue'
import CatalogObjectSelect from './CatalogObjectSelect.vue'

const props = defineProps<{
  kind: Kind
  entry: Entry
  structure: Schema['Structure']
  readCampus?: string
}>()
const emit = defineEmits<{ saved: []; reload: []; busy: [value: boolean] }>()
const { t } = useI18n()
const { principal } = useRuntime()
const target = ref<Entry>()
const reason = ref('')
const valid = computed(() => !isPending.value && (principal.value?.is_super_admin || !!reason.value.trim()))
const status = computed(() => props.entry.status === 'active' ? 'inactive' : 'active')
const { mutate, error, isPending } = useScopedMutation<{
  action: 'merge' | 'state'
  school: string
  kind: Kind
  entry: Entry
  target?: Entry
  reason?: string
}>(async (http, { action, school, kind, entry, target, reason }, key) => {
  if (action === 'merge' && !target) return
  await updateLifecycle(http, school, kind, entry, target, reason, key)
  emit('saved')
})
watch(isPending, (value) => emit('busy', value))
function act(action: 'merge' | 'state') {
  if (isPending.value || !valid.value) return
  mutate({
    action,
    school: props.structure.slug,
    kind: props.kind,
    entry: props.entry,
    target: action === 'merge' ? target.value : undefined,
    reason: reason.value.trim() || undefined,
  })
}
</script>
<template>
  <div class="flex flex-col gap-3">
    <Alert show-icon type="info" :message="t('catalog.mergeHint')" />
    <Form layout="vertical">
      <FormItem :label="t('page.catalog.mergeTarget')" html-for="merge-target">
        <CatalogObjectSelect
          input-id="merge-target"
          :disabled="isPending"
          :kind="kind"
          :structure="structure"
          :campus="readCampus"
          :exclude="entry.id"
          @select="target = $event"
        />
      </FormItem>
    </Form>
    <div v-if="target" class="mb-4 grid gap-3 md:grid-cols-2">
      <Card
        v-for="item in [entry, target]"
        :key="item.id"
        size="small"
        :title="t(item.id === entry.id ? 'catalog.source' : 'catalog.target')"
      >
        <p class="font-semibold">
          {{ item.name }} · <code>{{ item.short_code }}</code>
        </p>
        <p class="text-muted-foreground text-sm">
          {{ t('page.common.revisionValue', { value: item.revision }) }}
        </p>
        <p class="text-sm">{{ 'bio' in item ? item.bio : item.description }}</p>
      </Card>
    </div>
    <ReasonInput v-model="reason" />
    <CatalogAlert :error="error" can-reload @reload="emit('reload')" />
    <Space class="mt-4" wrap>
      <Button
        :disabled="!valid || isPending"
        :danger="status === 'inactive'"
        @click="act('state')"
        >{{ t(status === 'active' ? 'catalog.activate' : 'catalog.deactivate') }}</Button
      >
      <Popconfirm
        :title="t('catalog.mergeHint')"
        :ok-text="t('catalog.confirm')"
        :cancel-text="t('common.cancel')"
        :disabled="!valid || !target || isPending"
        @confirm="act('merge')"
      >
        <Button type="primary" :disabled="!valid || !target || isPending">{{
          t('catalog.confirm')
        }}</Button>
      </Popconfirm>
    </Space>
  </div>
</template>
