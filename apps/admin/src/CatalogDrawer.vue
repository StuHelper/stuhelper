<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Drawer, Tabs, TabPane } from 'ant-design-vue'
import { useRuntime } from '@stuhelper/vue-core'
import { useCatalogAccess, type Schema, type Entry, type Kind } from './catalog'
import CatalogEditForm from './CatalogEditForm.vue'
import CatalogLifecyclePanel from './CatalogLifecyclePanel.vue'

const props = defineProps<{
  kind: Kind
  entry?: Entry
  structure: Schema['Structure']
  campuses: Schema['Campus'][]
  campus: string
}>()
const emit = defineEmits<{ close: []; reload: [] }>()
const { t } = useI18n()
const { client } = useRuntime()
const { allows } = useCatalogAccess()
const active = ref('edit')
const version = ref(0)
const readCampus = computed(() => (allows('catalog.read') ? undefined : props.campus))
async function saved() {
  emit('close')
  await client.invalidateQueries({ queryKey: ['admin-catalog'] })
}
function reload() {
  version.value++
  emit('reload')
}
</script>
<template>
  <Drawer
    open
    :width="590"
    :title="
      entry
        ? entry.name + ' · ' + entry.short_code
        : t('catalog.create', { kind: t('catalog.' + kind) })
    "
    @close="emit('close')"
  >
    <Tabs v-model:active-key="active">
      <TabPane key="edit" :tab="t('catalog.editInfo')">
        <CatalogEditForm
          :key="version"
          v-bind="props"
          :read-campus="readCampus"
          @saved="saved"
          @reload="reload"
        />
      </TabPane>
      <TabPane v-if="entry" key="life" :tab="t('catalog.lifecycle')">
        <CatalogLifecyclePanel
          :key="version"
          :entry="entry"
          :kind="kind"
          :structure="structure"
          :read-campus="readCampus"
          @saved="saved"
          @reload="reload"
        />
      </TabPane>
    </Tabs>
  </Drawer>
</template>
