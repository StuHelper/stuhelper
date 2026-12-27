<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Select } from 'ant-design-vue'
import { allowsModeration, queueGrant } from '@stuhelper/client-core'
import { useRuntime, useScopedQuery } from '@stuhelper/vue-core'

const props = defineProps<{ school: string; disabled?: boolean }>()
const group = defineModel<string>()
const emit = defineEmits<{ change: [] }>()
const { principal } = useRuntime()
const { locale, t } = useI18n()
const manage = computed(() =>
  allowsModeration(principal.value, 'wiki.manage', { school: props.school, module: 'wiki' }),
)
const sections = useScopedQuery(
  'wiki-filter-sections',
  async (api) => {
    const params = { path: { school: props.school } }
    if (manage.value)
      return (await api().GET('/api/v1/admin/schools/{school}/wiki/sections', { params })).data!.items
    return (await api().GET('/api/v1/schools/{school}/wiki/sections', { params })).data!.items
  },
  () => [props.school, manage.value],
  { recoverAfterDenial: () => false },
)
const options = computed(() => {
  const grants =
    principal.value?.grants.filter(
      (g) =>
        queueGrant(g) &&
        (g.school === '*' || g.school === props.school) &&
        (g.module === '*' || g.module === 'wiki'),
    ) ?? []
  const all = principal.value?.is_super_admin || grants.some((g) => g.group_id === '*')
  const names = new Map(
    grants.filter((g) => g.group_id !== '*').map((g) => [g.group_id, g.group_id.slice(5)]),
  )
  for (const item of sections.data.value ?? []) {
    const key = 'wiki.' + item.id
    if (all || names.has(key)) names.set(key, item.names[locale.value] || item.names['zh-CN'])
  }
  return [
    { value: '', label: t('page.common.all') },
    ...Array.from(names, ([value, label]) => ({ value, label })),
  ]
})
</script>

<template>
  <Select
    data-testid="wiki-section-filter"
    class="min-w-48"
    :aria-label="t('wiki.section')"
    :value="group || ''"
    :options="options"
    :loading="sections.isFetching.value"
    :disabled="disabled"
    show-search
    option-filter-prop="label"
    @change="
      (value) => {
        group = String(value)
        emit('change')
      }
    "
  />
</template>
