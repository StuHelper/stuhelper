<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Select } from 'ant-design-vue'
import { useCatalogAccess, useCatalogPages, type Entry, type Kind, type Schema } from './catalog'
import CatalogAlert from './CatalogAlert.vue'

const props = defineProps<{
  kind: Kind
  campus?: string
  multiple?: boolean
  exclude?: string
  initial?: Schema['TeacherRef'][]
  structure: Schema['Structure']
}>()
const model = defineModel<string | string[]>()
const emit = defineEmits<{ select: [entry?: Entry] }>()
const { t } = useI18n()
const { manages } = useCatalogAccess()
const text = ref('')
const search = ref('')
watch(text, (value, _, cleanup) => {
  const timer = setTimeout(() => (search.value = value.trim()), 200)
  cleanup(() => clearTimeout(timer))
})
const { pages, rows } = useCatalogPages({
  kind: () => props.kind,
  query: () => ({
    campus: props.campus || undefined,
    q: search.value || undefined,
    status: 'active',
  }),
})
const options = computed(() => {
  const entries = new Map<string, Schema['TeacherRef']>()
  for (const entry of rows.value) {
    const campus = props.structure.campuses.find((c) => c.id === entry.campus_id)
    if (entry.id !== props.exclude && (props.multiple || manages(campus?.slug)))
      entries.set(entry.id, entry)
  }
  if (!search.value) for (const teacher of props.initial ?? []) entries.set(teacher.id, teacher)
  return [...entries.values()].map((item) => ({
    value: item.id,
    label: item.name + ' · ' + item.short_code,
  }))
})
function scroll(event: UIEvent) {
  const list = event.target as HTMLElement
  if (
    list.scrollTop + list.clientHeight >= list.scrollHeight - 20 &&
    pages.hasNextPage.value &&
    !pages.isFetching.value
  )
    void pages.fetchNextPage()
}
</script>
<template>
  <Select
    v-model:value="model"
    show-search
    allow-clear
    :filter-option="false"
    :loading="pages.isFetching.value"
    :mode="multiple ? 'multiple' : undefined"
    :options="options"
    :placeholder="t('catalog.choose')"
    @search="text = $event"
    @popup-scroll="scroll"
    @change="
      (value) =>
        emit(
          'select',
          rows.find((item) => item.id === value),
        )
    "
  />
  <CatalogAlert :error="pages.error.value" read @reload="pages.refetch()" />
</template>
