<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Select } from 'ant-design-vue'
import { useCatalogAccess, useCatalogPages, type Entry, type Kind, type Schema } from './api'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import CatalogAlert from './CatalogAlert.vue'

const props = defineProps<{
  inputId?: string
  disabled?: boolean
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
const known = ref(new Map<string, Schema['TeacherRef'] | Entry>())
watch(
  () => [props.initial, rows.value] as const,
  ([initial, loaded]) => {
    const next = new Map(known.value)
    for (const teacher of initial ?? []) if (!next.has(teacher.id)) next.set(teacher.id, teacher)
    for (const entry of loaded) next.set(entry.id, entry)
    known.value = next
  },
  { immediate: true },
)
const options = computed(() => {
  const entries = new Map<string, Schema['TeacherRef'] | Entry>()
  for (const entry of rows.value) {
    const campus = props.structure.campuses.find((c) => c.id === entry.campus_id)
    if (entry.id !== props.exclude && (props.multiple || manages(campus?.slug)))
      entries.set(entry.id, entry)
  }
  const selectedIds = Array.isArray(model.value) ? model.value : model.value ? [model.value] : []
  for (const id of selectedIds) {
    const cached = known.value.get(id)
    if (cached && id !== props.exclude) entries.set(id, cached)
  }
  if (!search.value) {
    for (const teacher of props.initial ?? []) {
      if (teacher.id !== props.exclude) entries.set(teacher.id, teacher)
    }
  }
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
function onChange(value: unknown) {
  const id = typeof value === 'string' ? value : ''
  const item = known.value.get(id)
  emit('select', item && 'revision' in item ? item : undefined)
}
</script>
<template>
  <div>
    <Select
      :id="inputId"
      class="w-full"
      :disabled="disabled"
      @keydown.esc="stopExpandedSelectEscape"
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
      @change="onChange"
    />
    <CatalogAlert :error="pages.error.value" read @reload="pages.refetch()" />
  </div>
</template>
