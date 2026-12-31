<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Form, FormItem, Select, Switch } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import {
  errorCode,
  useErrorText,
  useRuntime,
  useScopedMutation,
  useScopedQuery,
} from '@stuhelper/vue-core'
import { isConflict } from '../../shared/editing'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

type Rule = components['schemas']['ProfileScreeningSettings']['nickname_rule']

const { t } = useI18n()
const errorText = useErrorText()
const { principal, client, sessionEpoch } = useRuntime()

const query = useScopedQuery(
  'admin-profile-screening',
  async (api) => (await api().GET('/api/v1/admin/profile-screening')).data!,
)

const nicknameEnabled = ref(false)
const nicknameRule = ref<Rule>('pass')
const avatarEnabled = ref(false)
const avatarRule = ref<Rule>('pass')
const reason = ref('')
const saved = ref(false)

watch(
  () => query.data.value,
  (val) => {
    if (!val) return
    nicknameEnabled.value = val.nickname_enabled
    nicknameRule.value = val.nickname_rule
    avatarEnabled.value = val.avatar_enabled
    avatarRule.value = val.avatar_rule
  },
  { immediate: true },
)

const save = useScopedMutation<{
  expected_revision: number
  nickname_enabled: boolean
  nickname_rule: Rule
  avatar_enabled: boolean
  avatar_rule: Rule
  reason?: string
}>(async (http, body) => {
  const epoch = sessionEpoch.value
  await http.api().PUT('/api/v1/admin/profile-screening', { body })
  reason.value = ''
  await client.invalidateQueries({ queryKey: ['admin-profile-screening', epoch] })
  saved.value = true
})

const rules: Rule[] = ['pass', 'refer', 'reject']

function submit() {
  if (!query.data.value || save.isPending.value) return
  saved.value = false
  save.mutate(
    {
      expected_revision: query.data.value.revision,
      nickname_enabled: nicknameEnabled.value,
      nickname_rule: nicknameRule.value,
      avatar_enabled: avatarEnabled.value,
      avatar_rule: avatarRule.value,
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
  <AdminPage :title="t('profileScreening.title')" :description="t('profileScreening.description')">
    <LoadState
      :status="query.error.value ? 'error' : query.data.value ? 'ready' : 'loading'"
      :error="query.error.value ? errorCode(query.error.value) : ''"
      @retry="query.refetch()"
    >
      <Card v-if="query.data.value" class="max-w-2xl">
        <Form :disabled="save.isPending.value" layout="vertical" @submit.prevent="submit">
          <FormItem :label="t('profileScreening.nicknameEnabled')">
            <Switch v-model:checked="nicknameEnabled" data-testid="screening-nickname-enabled" />
          </FormItem>
          <FormItem :label="t('profileScreening.nicknameRule')">
            <Select
              v-model:value="nicknameRule"
              :disabled="!nicknameEnabled"
              data-testid="screening-nickname-rule"
              :options="rules.map((r) => ({ value: r, label: t('profileScreening.rules.' + r) }))"
            />
          </FormItem>
          <FormItem :label="t('profileScreening.avatarEnabled')">
            <Switch v-model:checked="avatarEnabled" data-testid="screening-avatar-enabled" />
          </FormItem>
          <FormItem :label="t('profileScreening.avatarRule')">
            <Select
              v-model:value="avatarRule"
              :disabled="!avatarEnabled"
              data-testid="screening-avatar-rule"
              :options="rules.map((r) => ({ value: r, label: t('profileScreening.rules.' + r) }))"
            />
          </FormItem>
          <ReasonInput v-model="reason" />
          <Alert v-if="saved" type="success" :message="t('profileScreening.saved')" class="mb-3" />
          <Alert
            v-if="save.error.value"
            type="error"
            :message="errorText(save.error.value)"
            class="mb-3"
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
      </Card>
    </LoadState>
  </AdminPage>
</template>
