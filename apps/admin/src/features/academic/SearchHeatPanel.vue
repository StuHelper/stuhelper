<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Form, FormItem, InputNumber, Space } from 'ant-design-vue'
import {
  errorCode,
  hasPermission,
  useErrorText,
  useRuntime,
  useScopedMutation,
  useScopedQuery,
} from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import { isConflict } from '../../shared/editing'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

const { t } = useI18n()
const errorText = useErrorText()
const { principal, client, sessionEpoch } = useRuntime()
const canManage = computed(() => hasPermission(principal.value, 'catalog.manage', true))

const query = useScopedQuery(
  'admin-search-heat',
  async (api) => {
    if (!canManage.value) return null
    return (await api().GET('/api/v1/admin/search/heat-weights')).data!
  },
  () => canManage.value,
)

const viewWeight = ref(1)
const favoriteWeight = ref(3)
const reviewWeight = ref(5)
const interactionWeight = ref(2)
const windowDays = ref(30)
const minSamples = ref(1)
const reason = ref('')
const saved = ref(false)

watch(
  () => query.data.value,
  (val) => {
    if (!val) return
    viewWeight.value = val.view_weight
    favoriteWeight.value = val.favorite_weight
    reviewWeight.value = val.review_weight
    interactionWeight.value = val.interaction_weight
    windowDays.value = val.window_days
    minSamples.value = val.min_samples
  },
  { immediate: true },
)

const save = useScopedMutation<components['schemas']['UpdateSearchHeatWeightsRequest']>(
  async (http, body) => {
    const epoch = sessionEpoch.value
    await http.api().PUT('/api/v1/admin/search/heat-weights', { body })
    reason.value = ''
    await client.invalidateQueries({ queryKey: ['admin-search-heat', epoch] })
    saved.value = true
  },
)

function submit() {
  if (!query.data.value || save.isPending.value) return
  saved.value = false
  save.mutate(
    {
      expected_revision: query.data.value.revision,
      view_weight: viewWeight.value,
      favorite_weight: favoriteWeight.value,
      review_weight: reviewWeight.value,
      interaction_weight: interactionWeight.value,
      window_days: windowDays.value,
      min_samples: minSamples.value,
      reason: reason.value.trim() || undefined,
    },
    {
      onError(err) {
        if (isConflict(err)) void query.refetch()
      },
    },
  )
}
</script>

<template>
  <Card v-if="canManage" size="small" :title="t('catalog.heatWeights.title')">
    <LoadState
      :status="query.error.value ? 'error' : query.data.value ? 'ready' : 'loading'"
      :error="query.error.value ? errorCode(query.error.value) : ''"
      @retry="query.refetch()"
    >
      <Form
        v-if="query.data.value"
        layout="vertical"
        :disabled="save.isPending.value"
        @submit.prevent="submit"
      >
        <Space wrap>
          <FormItem :label="t('catalog.heatWeights.view')">
            <InputNumber v-model:value="viewWeight" :min="0" :max="1000" :step="0.5" />
          </FormItem>
          <FormItem :label="t('catalog.heatWeights.favorite')">
            <InputNumber v-model:value="favoriteWeight" :min="0" :max="1000" :step="0.5" />
          </FormItem>
          <FormItem :label="t('catalog.heatWeights.review')">
            <InputNumber v-model:value="reviewWeight" :min="0" :max="1000" :step="0.5" />
          </FormItem>
          <FormItem :label="t('catalog.heatWeights.interaction')">
            <InputNumber v-model:value="interactionWeight" :min="0" :max="1000" :step="0.5" />
          </FormItem>
          <FormItem :label="t('catalog.heatWeights.windowDays')">
            <InputNumber v-model:value="windowDays" :min="1" :max="366" />
          </FormItem>
          <FormItem :label="t('catalog.heatWeights.minSamples')">
            <InputNumber v-model:value="minSamples" :min="1" :max="10000" />
          </FormItem>
        </Space>
        <ReasonInput v-model="reason" />
        <Alert v-if="saved" type="success" :message="t('catalog.heatWeights.saved')" class="mb-2" />
        <Alert
          v-if="save.error.value"
          type="error"
          :message="errorText(save.error.value)"
          class="mb-2"
        />
        <Button
          type="primary"
          html-type="submit"
          :loading="save.isPending.value"
          :disabled="!principal?.is_super_admin && !reason.trim()"
        >
          {{ t('page.common.save') }}
        </Button>
      </Form>
    </LoadState>
  </Card>
</template>
