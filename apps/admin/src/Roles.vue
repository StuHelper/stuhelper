<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, Modal, Tag } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import ReasonInput from './ReasonInput.vue'
import { covers, schoolScope } from './scope'
type Role = components['schemas']['RolesRow']
const { t } = useI18n()
const { principal } = useRuntime()
const { data, error, refetch } = useScopedQuery(
  'roles',
  async (api) => (await api().GET('/api/v1/admin/roles')).data ?? [],
)
const globalPermission = (permission: string) =>
  principal.value?.grants.some((g) => g.permission === permission && covers(g, schoolScope()))
const manage = computed(
  () => principal.value?.is_super_admin || globalPermission('platform.roles.manage'),
)
const options = computed(
  () =>
    data.value
      ?.find((r) => r.code === 'super_admin' && r.is_system)
      ?.permissions?.filter(
        (p) =>
          principal.value?.is_super_admin || (!p.startsWith('platform.') && globalPermission(p)),
      ) ?? [],
)
const draft = ref<Role>()
const deleting = ref(false)
const reason = ref('')
function edit(role?: Role, remove = false) {
  draft.value = role
    ? { ...role, permissions: [...(role.permissions ?? [])] }
    : { code: '', permissions: [], is_system: false, id: '' }
  deleting.value = remove
  reason.value = ''
  save.reset()
}
const save = useScopedMutation<Role>(async (http, role) => {
  const params = { path: { id: role.id } }
  const body = { reason: reason.value.trim() || undefined }
  const change = { ...body, code: role.code, permissions: role.permissions ?? [] }
  if (deleting.value) await http.api().DELETE('/api/v1/admin/roles/{id}', { params, body })
  else if (role.id) await http.api().PUT('/api/v1/admin/roles/{id}', { params, body: change })
  else await http.api().POST('/api/v1/admin/roles', { body: change })
  draft.value = undefined
  await refetch()
})
</script>
<template>
  <Alert v-if="error" type="error" :message="t(errorKey(error))" />
  <Button v-if="manage && options.length && !draft" type="primary" @click="edit()">
    {{ t('roles.create') }}
  </Button>
  <Modal
    :open="!!(manage && draft)"
    :title="
      draft
        ? deleting
          ? t('roles.delete')
          : draft.id
            ? t('roles.edit')
            : t('roles.create')
        : ''
    "
    :footer="null"
    @cancel="draft = undefined"
  >
    <form v-if="draft" class="stack" @submit.prevent="save.mutate(draft)">
      <Alert v-if="deleting" type="warning" :message="t('roles.confirm', { code: draft.code })" />
      <template v-else>
        <label>
          {{ t('roles.code') }}
          <Input v-model:value="draft.code" name="code" required pattern="[a-z][a-z0-9_]{0,63}" />
        </label>
        <fieldset>
          <legend>{{ t('roles.permissions') }}</legend>
          <div class="choices">
            <label v-for="permission in options" :key="permission">
              <input v-model="draft.permissions" type="checkbox" :value="permission" />
              {{ t('permission.' + permission) }}
            </label>
          </div>
        </fieldset>
      </template>
      <ReasonInput v-model="reason" />
      <Alert v-if="save.error.value" type="error" :message="t(errorKey(save.error.value))" />
      <div class="row">
        <Button
          html-type="submit"
          type="primary"
          :danger="deleting"
          :disabled="!deleting && !draft.permissions?.length"
          :loading="save.isPending.value"
        >
          {{ deleting ? t('roles.delete') : t('policies.save') }}
        </Button>
        <Button :disabled="save.isPending.value" @click="draft = undefined">
          {{ t('common.cancel') }}
        </Button>
      </div>
    </form>
  </Modal>
  <Card v-for="role in data" :key="role.id" :data-testid="role.code" :title="role.code">
    <template #extra>
      <Tag v-if="role.is_system" color="blue">{{ t('roles.system') }}</Tag>
      <div
        v-else-if="manage && !draft && role.permissions?.every((p) => options.includes(p))"
        class="row"
      >
        <Button @click="edit(role)">{{ t('roles.edit') }}</Button>
        <Button danger @click="edit(role, true)">{{ t('roles.delete') }}</Button>
      </div>
    </template>
    <div class="row tags">
      <Tag v-for="permission in role.permissions" :key="permission" :title="permission">
        {{ t('permission.' + permission) }}
      </Tag>
    </div>
  </Card>
</template>
