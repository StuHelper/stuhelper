<script setup lang="ts">
import { HttpError } from '@stuhelper/client-core'
import { errorCode } from '@stuhelper/vue-core'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AsyncState from '../../shared/ui/AsyncState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { useNotificationPreferences, useUpdatePreferences } from './api'

const { t } = useI18n()
const emit = defineEmits<{ close: [] }>()
const { data, isFetching, error, refetch } = useNotificationPreferences()
const save = useUpdatePreferences()
const conflict = computed(
  () => save.error.value instanceof HttpError && save.error.value.status === 409,
)
const busy = computed(() => save.isPending.value || isFetching.value)
const settings = ['reply_enabled', 'like_enabled'] as const
const draft = ref<typeof data.value>()
const current = computed(() => draft.value ?? data.value)

function toggle(key: (typeof settings)[number]) {
  if (!current.value || busy.value) return
  save.reset()
  draft.value = { ...current.value, [key]: !current.value[key] }
}

function submit() {
  if (!draft.value || busy.value) return
  const { revision, reply_enabled, like_enabled } = draft.value
  save.mutate(
    { expected_revision: revision, reply_enabled, like_enabled },
    {
      onSuccess: () => emit('close'),
      onError: (failure) => {
        if (failure instanceof HttpError && failure.status === 409) {
          draft.value = undefined
          void refetch()
        }
      },
    },
  )
}
</script>

<template>
  <SheetDialog
    open
    :title="t('notifications.preferences.title')"
    :description="t('notifications.preferences.always')"
    @close="!save.isPending.value && emit('close')"
  >
    <AsyncState
      :status="error ? 'error' : !data ? 'loading' : 'ready'"
      :error="errorCode(error)"
      @retry="refetch()"
    >
      <form v-if="current" class="stack" @submit.prevent="submit">
        <label v-for="key in settings" :key="key" class="check switch">
          <input
            type="checkbox"
            role="switch"
            :name="key"
            :checked="current[key]"
            :disabled="busy"
            @change="toggle(key)"
          />
          <span>{{ t('notifications.preferences.' + key) }}</span>
        </label>
        <p v-if="conflict && !isFetching" class="notice notice-warning" role="alert">
          {{ t('notifications.preferences.conflict') }}
        </p>
        <ErrorNotice
          v-else-if="save.error.value && !conflict"
          :code="errorCode(save.error.value)"
          @retry="submit"
        />
        <div class="form-actions">
          <button class="btn btn-primary" type="submit" :disabled="busy || !draft">
            {{ t('notifications.preferences.save') }}
          </button>
        </div>
      </form>
    </AsyncState>
  </SheetDialog>
</template>
