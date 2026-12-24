<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  useRuntime,
  useCapabilities,
  useScopedQuery,
  useScopedMutation,
  useFormat,
  useErrorText,
} from '@stuhelper/vue-core'
import { askConfirm } from '../../shared/ui/confirm'

const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const { sessionEpoch, denialEpoch, principal } = useRuntime()
const { data: capabilities } = useCapabilities()
const wechat = computed(
  () =>
    capabilities.value?.enabled?.includes('auth.wechat_mp') &&
    !principal.value?.closure_effective_at,
)
const {
  data: sessions,
  error,
  refetch,
} = useScopedQuery(
  'my-sessions',
  async (api) => (await api().GET('/api/v1/auth/sessions')).data ?? [],
  () => null,
  { staleTime: 0, refetchOnWindowFocus: true },
)
const code = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let generation = 0
function forget() {
  generation++
  clearTimeout(timer)
  code.value = ''
}
onBeforeUnmount(forget)
onDeactivated(forget)
watch([sessionEpoch, denialEpoch, wechat], forget, { flush: 'sync' })
const mutation = useScopedMutation<{ id: string } | 'others' | 'bind'>(async (http, input) => {
  forget()
  const seq = generation
  const api = http.api()
  if (input === 'bind') {
    const { data } = await api.POST('/api/v1/auth/wechat/bind-code')
    if (seq === generation && data) {
      code.value = data.bind_code
      timer = setTimeout(forget, data.expires_in * 1000)
    }
    return
  }
  if (input === 'others') await api.POST('/api/v1/auth/sessions/revoke-others')
  else await api.DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id: input.id } } })
  if (seq === generation) await refetch()
})
async function revoke(id?: string) {
  const epoch = sessionEpoch.value
  if (
    (await askConfirm(t(id ? 'devices.confirmOne' : 'devices.confirmOthers'))) &&
    epoch === sessionEpoch.value
  )
    mutation.mutate(id ? { id } : 'others')
}
</script>
<template>
  <section class="section devices" aria-labelledby="devices-title">
    <h2 id="devices-title" class="d-title">{{ t('devices.title') }}</h2>
    <p v-if="error" role="alert">
      {{ errorText(error) }}
      <button class="btn btn-sm" type="button" @click="refetch()">{{ t('common.retry') }}</button>
    </p>
    <ul class="group">
      <li v-for="device in sessions" :key="device.id" class="group-row">
        <span class="group-body">
          <strong class="group-title"
            ><bdi v-if="device.device_label">{{ device.device_label }} · </bdi
            >{{ t('devices.' + device.client_kind) }}</strong
          >
          <small class="muted"
            >{{ format.dateTime(device.created_at) }} –
            {{ format.dateTime(device.expires_at) }}</small
          >
        </span>
        <span v-if="device.current" class="tag">{{ t('devices.current') }}</span>
        <button
          v-else
          class="btn btn-sm"
          type="button"
          :disabled="mutation.isPending.value"
          @click="revoke(device.id)"
        >
          {{ t('devices.revoke') }}
        </button>
      </li>
    </ul>
    <div class="form-actions">
      <button
        v-if="sessions?.some((d) => !d.current)"
        class="btn"
        type="button"
        :disabled="mutation.isPending.value"
        @click="revoke()"
      >
        {{ t('devices.others') }}
      </button>
      <button
        v-if="wechat"
        class="btn"
        type="button"
        :disabled="mutation.isPending.value"
        @click="mutation.mutate('bind')"
      >
        {{ t('devices.bind') }}
      </button>
    </div>
    <p v-if="code" role="status">
      {{ t('devices.hint') }} <bdi dir="ltr">{{ code }}</bdi>
    </p>
    <p v-if="mutation.error.value" role="alert">{{ errorText(mutation.error.value) }}</p>
  </section>
</template>
<style scoped>
.devices {
  overflow-wrap: anywhere;
}
.devices .group-row {
  display: flex;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.devices .group-body {
  flex: 1 1 10rem;
  min-inline-size: 0;
}
.devices .btn,
.devices .group-title {
  white-space: normal;
  max-inline-size: 100%;
  block-size: auto;
}
.devices bdi {
  user-select: all;
}
</style>
