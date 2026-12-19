<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Descriptions, DescriptionsItem, Drawer, Tabs, TabPane, Tag } from 'ant-design-vue'
import { useRuntime } from '@stuhelper/vue-core'
import { useCatalogAccess, type Schema, type Entry, type Kind } from './api'
import CatalogEditForm from './CatalogEditForm.vue'
import CatalogLifecyclePanel from './CatalogLifecyclePanel.vue'

const props = defineProps<{
  kind: Kind
  entry?: Entry
  structure: Schema['Structure']
  campuses: Schema['Campus'][]
  campus: string
  formKey: number
  missing?: boolean
}>()
const emit = defineEmits<{ close: []; reload: [] }>()
const { t, locale } = useI18n()
const { client } = useRuntime()
const { allows, manages } = useCatalogAccess()
const active = ref('edit')
const busy = ref(false)
const readCampus = computed(() => (allows('catalog.read') ? undefined : props.campus))
const mergeCampus = computed(() =>
  !manages() && props.campuses.length === 1 ? props.campuses[0].slug : readCampus.value,
)
const date = computed(
  () => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }),
)
async function saved() {
  emit('close')
  await client.invalidateQueries({ queryKey: ['admin-catalog'] })
}
</script>
<template>
  <Drawer
    open
    :width="720"
    destroy-on-close
    :mask-closable="false"
    :closable="!busy"
    :keyboard="!busy"
    :title="
      entry
        ? entry.name + ' · ' + entry.short_code
        : t('catalog.create', { kind: t('catalog.' + kind) })
    "
    @close="!busy && emit('close')"
  >
    <div class="flex flex-col gap-4">
      <Alert v-if="missing" type="warning" show-icon :message="t('catalog.entryGone')" />
      <Descriptions v-if="entry" size="small" :column="{ xs: 1, sm: 2 }" bordered>
        <DescriptionsItem :label="t('catalog.status')">
          <Tag
            :color="
              entry.status === 'active' ? 'green' : entry.status === 'merged' ? 'purple' : 'orange'
            "
            >{{ t('catalog.' + entry.status) }}</Tag
          >
        </DescriptionsItem>
        <DescriptionsItem :label="t('policies.revision')">{{ entry.revision }}</DescriptionsItem>
        <DescriptionsItem :label="t('catalog.school')">{{ structure.name }}</DescriptionsItem>
        <DescriptionsItem :label="t('catalog.updated')">{{
          date.format(new Date(entry.updated_at))
        }}</DescriptionsItem>
        <DescriptionsItem v-if="entry.aliases?.length" :label="t('page.catalog.aliases')" :span="2">
          {{ new Intl.ListFormat(locale).format(entry.aliases) }}
        </DescriptionsItem>
      </Descriptions>
      <Tabs v-model:active-key="active">
        <TabPane :disabled="busy" key="edit" :tab="t('catalog.editInfo')">
          <CatalogEditForm
            :key="formKey"
            v-bind="props"
            :read-campus="readCampus"
            @busy="busy = $event"
            @saved="saved"
            @reload="emit('reload')"
          />
        </TabPane>
        <TabPane :disabled="busy" v-if="entry" key="life" :tab="t('catalog.lifecycle')">
          <CatalogLifecyclePanel
            :key="formKey"
            :entry="entry"
            :kind="kind"
            :structure="structure"
            :read-campus="mergeCampus"
            @busy="busy = $event"
            @saved="saved"
            @reload="emit('reload')"
          />
        </TabPane>
      </Tabs>
    </div>
  </Drawer>
</template>
