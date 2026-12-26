<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { HttpClient } from '@stuhelper/client-core'
import { useI18n } from 'vue-i18n'
import { useScopedQuery, errorCode, useRuntime } from '@stuhelper/vue-core'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { kinds, linkedKinds, type Meta } from './api'
const props = defineProps<{ school: string; kind: string; id: string; label?: string; options: Meta['extension_channels'] }>()
const emit = defineEmits<{ change: [kind: string, id: string] }>()
const { t } = useI18n()
const { extensions } = useRuntime()
const provider = (kind: string) => extensions.find((ext) => Object.hasOwn(ext.communityTargets ?? {}, kind))?.communityTargets?.[kind]
const choices = computed(() => linkedKinds(props.options).filter((kind) =>
  kinds.some((item) => item === kind) || provider(kind),
))
const labelKey = (kind: string) => provider(kind)?.label ?? 'search.kinds.' + kind
const q = ref<string>()
const selected = ref<{ id: string; name: string }>()
watch(
  () => [props.school, props.kind],
  () => {
    selected.value = undefined
    q.value = undefined
  },
)
async function targets(
  api: ReturnType<HttpClient['forQuery']>,
  query: { q?: string; id?: string },
) {
  const path = { school: props.school }
  const custom = provider(props.kind)
  if (path.school && custom && choices.value.includes(props.kind))
    return custom.search(api, path.school, query)
  const kind = kinds.find((k) => k === props.kind)
  if (!path.school || !kind) return []
  const params = { path, query: { ...query, limit: query.id ? 1 : 20 } }
  if (kind === 'course')
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!.items
  if (kind === 'teacher')
    return (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!.items
  return (await api().GET('/api/v1/schools/{school}/resources', { params })).data!.items.map(
    (i) => ({ id: i.id, name: i.version.title }),
  )
}
const { data, error, refetch } = useScopedQuery(
  'community-targets',
  async (api) => (q.value === undefined ? [] : targets(api, { q: q.value || undefined })),
  () => [props.school, props.kind, q.value],
)
const known = computed(
  () => props.label || (selected.value?.id === props.id ? selected.value.name : ''),
)
const lookupID = computed(() => (known.value ? '' : props.id))
const lookup = useScopedQuery(
  'community-target',
  async (api) =>
    lookupID.value ? ((await targets(api, { id: lookupID.value }))[0]?.name ?? null) : null,
  () => [props.school, props.kind, lookupID.value],
)
function choose(id: string) {
  selected.value = data.value?.find((r) => r.id === id)
  emit('change', props.kind, id)
}
</script>
<template>
  <div class="fields">
    <label class="field"
      >{{ t('community.link') }}
      <AppSelect
        class="select"
        name="linked-kind"
        :model-value="kind"
        @update:model-value="emit('change', $event, '')"
      >
        <option value="">{{ t('common.notSpecified') }}</option>
        <option v-for="k in choices" :key="k" :value="k">{{ t(labelKey(k)) }}</option>
      </AppSelect></label
    >
    <label v-if="kind" class="field"
      >{{ t(labelKey(kind)) }}
      <AppSelect
        remote
        class="select"
        name="linked-id"
        :model-value="id"
        :selected-label="
          known ||
          lookup.data.value ||
          t(lookup.isPending.value ? 'common.loading' : 'common.unknown')
        "
        @search="q = $event"
        @update:model-value="choose"
      >
        <option value="">{{ t('common.choose') }}</option>
        <option v-for="r in data" :key="r.id" :value="r.id">{{ r.name }}</option>
      </AppSelect></label
    >
    <ErrorNotice
      v-if="lookup.error.value"
      :code="errorCode(lookup.error.value)"
      @retry="lookup.refetch()"
    />
    <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
  </div>
</template>
