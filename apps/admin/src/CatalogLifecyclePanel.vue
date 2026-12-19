<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Popconfirm } from 'ant-design-vue'
import { useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import type { Schema, Entry, Kind } from './catalog'
import ReasonInput from './ReasonInput.vue'
import CatalogAlert from './CatalogAlert.vue'
import CatalogPicker from './CatalogPicker.vue'

const props = defineProps<{
  kind: Kind
  entry: Entry
  structure: Schema['Structure']
  readCampus?: string
}>()
const emit = defineEmits<{ saved: []; reload: []; busy: [value: boolean] }>()
const { t } = useI18n()
const { principal } = useRuntime()
const { entry, kind, structure } = props
const target = ref<Entry>()
const reason = ref('')
const valid = computed(() => principal.value?.is_super_admin || !!reason.value.trim())
const status = entry.status === 'active' ? 'inactive' : 'active'
const { mutate, error, isPending } = useScopedMutation<'merge' | 'state'>(
  async (http, action, key) => {
    const api = http.api()
    const path = { school: structure.slug, id: entry.id }
    const note = reason.value.trim() || undefined
    if (action === 'merge') {
      if (!target.value) return
      const params = { path, header: { 'Idempotency-Key': key } }
      const body = {
        reason: note,
        source_revision: entry.revision,
        target_revision: target.value.revision,
        target_id: target.value.id,
      }
      if (kind === 'course')
        await api.POST('/api/v1/admin/schools/{school}/courses/{id}/merge', { params, body })
      else await api.POST('/api/v1/admin/schools/{school}/teachers/{id}/merge', { params, body })
    } else {
      const body = { reason: note, revision: entry.revision, status } as const
      if (kind === 'course')
        await api.PATCH('/api/v1/admin/schools/{school}/courses/{id}', { params: { path }, body })
      else
        await api.PATCH('/api/v1/admin/schools/{school}/teachers/{id}', { params: { path }, body })
    }
    emit('saved')
  },
)
watch(isPending, (value) => emit('busy', value))
function act(action: 'merge' | 'state') {
  if (isPending.value) return
  mutate(action)
}
</script>
<template>
  <div class="stack">
    <Alert show-icon type="info" :message="t('catalog.mergeHint')" />
    <label
      >{{ t('catalog.target') }}
      <CatalogPicker
        :kind="kind"
        :structure="structure"
        :campus="readCampus"
        :exclude="entry.id"
        @select="target = $event"
      />
    </label>
    <div v-if="target" class="catalog-fields">
      <Card
        v-for="item in [entry, target]"
        :key="item.id"
        size="small"
        :title="t(item.id === entry.id ? 'catalog.source' : 'catalog.target')"
      >
        <strong>{{ item.name }}</strong><code>{{ item.short_code }}</code>
        {{ t('policies.revision') }} {{ item.revision }}
      </Card>
    </div>
    <ReasonInput v-model="reason" />
    <CatalogAlert :error="error" can-reload @reload="emit('reload')" />
    <div class="row">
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
    </div>
  </div>
</template>
