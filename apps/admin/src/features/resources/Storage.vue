<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  useScopedQuery,
  useScopedMutation,
  useRuntime,
  hasPermission,
  errorCode,
  useErrorText,
  useFormat,
} from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Alert, Card, Button, Tag, Statistic } from 'ant-design-vue'
import LoadState from '../../shared/ui/LoadState.vue'
import AdminTabs from '../../shared/ui/AdminTabs.vue'
import StorageIntake from './StorageIntake.vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

const { t } = useI18n(),
  format = useFormat(),
  errorText = useErrorText(),
  { principal, sessionEpoch } = useRuntime()

const { data, error, refetch, isFetching } = useScopedQuery(
  'storage-status',
  async (api) => (await api().GET('/api/v1/admin/storage/status')).data!,
)

const canManage = computed(() => hasPermission(principal.value, 'storage.manage', true))
const reason = ref('')
const rotating = ref(false)
const rewrapError = ref<unknown>()
const rewrapSummary = ref<{ count: number; remaining: number }>()

watch(sessionEpoch, () => {
  reason.value = ''
  rotating.value = false
  rewrapError.value = undefined
  rewrapSummary.value = undefined
})

const rewrapPage = useScopedMutation<
  { after?: string; reason?: string },
  { rewrapped: number; remaining: number; next_after?: string; done: boolean }
>(async (http, input, key) => {
  const { data: result } = await http.api().POST('/api/v1/admin/storage/rewrap-keys', {
    params: { header: { 'Idempotency-Key': key } },
    body: {
      after: input.after,
      limit: 100,
      reason: input.reason || undefined,
    },
  })
  return result!
})

async function runRewrap() {
  if (rotating.value || !data.value?.encryption_enabled) return
  const trimmedReason = reason.value.trim()
  if (!principal.value?.is_super_admin && !trimmedReason) return
  const epoch = sessionEpoch.value
  rotating.value = true
  rewrapError.value = undefined
  rewrapSummary.value = undefined
  let total = 0
  let remaining = 0
  let after: string | undefined
  try {
    for (;;) {
      if (epoch !== sessionEpoch.value) return
      const page = await rewrapPage.mutateAsync({
        after,
        reason: trimmedReason || undefined,
      })
      if (epoch !== sessionEpoch.value) return
      total += page.rewrapped
      remaining = page.remaining
      if (page.done || !page.next_after) break
      after = page.next_after
    }
    rewrapSummary.value = { count: total, remaining }
    reason.value = ''
    await refetch()
  } catch (err) {
    if (epoch === sessionEpoch.value) rewrapError.value = err
  } finally {
    if (epoch === sessionEpoch.value) rotating.value = false
  }
}
</script>
<template>
  <AdminPage :title="t('resources.storage')">
    <template #extra
      ><Button :loading="isFetching" @click="refetch()">{{
        t('resources.refresh')
      }}</Button></template
    >
    <AdminTabs>
      <template #intake><StorageIntake /></template>
      <template #default>
        <LoadState
          :status="error ? 'error' : data ? 'ready' : 'loading'"
          :error="errorCode(error)"
          @retry="refetch()"
        >
          <div v-if="data" class="grid gap-4">
            <div class="grid gap-4 md:grid-cols-3">
              <Card :title="t('resources.driver')"
                >{{ data.driver }}
                <Tag :color="data.healthy ? 'green' : 'red'">{{
                  t(data.healthy ? 'resources.healthy' : 'resources.failed')
                }}</Tag></Card
              >
              <Card><Statistic :title="t('resources.blobs')" :value="format.number(data.blobs)" /></Card>
              <Card><Statistic :title="t('resources.bytes')" :value="format.bytes(data.bytes)" /></Card>
            </div>

            <div class="grid gap-4 md:grid-cols-3">
              <Card :title="t('resources.encryption')">
                <div class="grid gap-2">
                  <div>
                    <Tag :color="data.encryption_enabled ? 'green' : 'default'">{{
                      t(
                        data.encryption_enabled
                          ? 'resources.encryptionEnabled'
                          : 'resources.encryptionDisabled',
                      )
                    }}</Tag>
                  </div>
                  <div v-if="data.active_key_id" class="text-xs text-muted-foreground">
                    {{ t('resources.activeKeyId') }}:
                    <code data-testid="storage-active-key-id">{{ data.active_key_id }}</code>
                  </div>
                </div>
              </Card>
              <Card>
                <Statistic
                  :title="t('resources.restrictedBlobs')"
                  :value="format.number(data.restricted_blobs)"
                />
              </Card>
              <Card>
                <Statistic
                  :title="t('resources.pendingRewrap')"
                  :value="format.number(data.pending_rewrap_blobs)"
                />
              </Card>
            </div>

            <Card :title="t('resources.replicas')">
              <div class="grid gap-4 md:grid-cols-3">
                <Statistic
                  :title="t('resources.replicasHealthy')"
                  :value="format.number(data.managed_replicas_healthy)"
                />
                <Statistic
                  :title="t('resources.replicasDraining')"
                  :value="format.number(data.managed_replicas_draining)"
                />
                <Statistic
                  :title="t('resources.replicasCorrupt')"
                  :value="format.number(data.managed_replicas_corrupt)"
                />
              </div>
            </Card>

            <Card v-if="canManage && data.encryption_enabled" :title="t('resources.rewrapTitle')">
              <form class="grid max-w-xl gap-3" @submit.prevent="runRewrap">
                <p class="m-0 text-sm text-muted-foreground">{{ t('resources.rewrapHint') }}</p>
                <ReasonInput v-model="reason" />
                <Alert
                  v-if="rewrapError"
                  type="error"
                  show-icon
                  :message="errorText(rewrapError)"
                />
                <Alert
                  v-if="rewrapSummary"
                  type="success"
                  show-icon
                  data-testid="storage-rewrap-result"
                  :message="t('resources.rewrapDone', rewrapSummary)"
                />
                <div>
                  <Button
                    type="primary"
                    html-type="submit"
                    data-testid="storage-rewrap-btn"
                    :loading="rotating"
                    :disabled="!principal?.is_super_admin && !reason.trim()"
                    >{{ t('resources.rewrapAction') }}</Button
                  >
                </div>
              </form>
            </Card>
          </div>
        </LoadState>
      </template>
    </AdminTabs>
  </AdminPage>
</template>
