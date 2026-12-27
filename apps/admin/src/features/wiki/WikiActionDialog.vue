<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Input, Modal, Select, Space } from 'ant-design-vue'
import { HttpError } from '@stuhelper/client-core'
import { useErrorText, useFormat, useRuntime } from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { useWikiActions, type Action, type Restricted, type Revision, type WikiPage } from './api'

const props = defineProps<{ page: WikiPage; action: Action; revision?: Revision; impact: string }>()
const emit = defineEmits<{ close: []; refresh: [conflict: boolean, message?: string] }>()
const { t } = useI18n()
const { http, principal, sessionEpoch, denialEpoch } = useRuntime()
const format = useFormat()
const errorText = useErrorText()
const operations = useWikiActions()
const republish = computed(() => props.action === 'rollback' && props.page.state === 'hidden')
const reason = ref('')
const summary = ref('')
const levels = ['open', 'trusted', 'reviewers'] as const
const protection = ref(levels.find(level => level === props.page.protection) ?? 'open')
const pending = ref(false)
const error = ref('')
const history = shallowRef<Restricted>()
const lifetime = new AbortController()
const session = http.binarySignal

function clear() {
  lifetime.abort()
  history.value = undefined
  reason.value = ''
  session.removeEventListener('abort', close)
}
function close() {
  clear()
  emit('close')
}
session.addEventListener('abort', close, { once: true })
watch([sessionEpoch, denialEpoch], close, { flush: 'sync' })
onBeforeUnmount(clear)

async function submit() {
  const { page, action, revision } = props
  if (pending.value || (!principal.value?.is_super_admin && !reason.value.trim())) return
  const path = { school: page.school, short_code: page.short_code }
  const { signal } = lifetime
  pending.value = true
  error.value = ''
  try {
    if (action === 'history' && revision) {
      const result = await operations.read(path, { reason: reason.value.trim(), revision_id: revision.id }, signal)
      if (!signal.aborted) {
        history.value = result
        reason.value = ''
      }
    } else if (action === 'rollback') {
      if (!revision || !summary.value.trim()) return
      const result = await operations.rollback(path, {
        target_revision_id: revision.id, summary: summary.value.trim(), reason: reason.value.trim(),
        expected_page_revision: page.revision,
      })
      if (!signal.aborted) emit('refresh', false, t(result.checked_from_revision_id ? 'wiki.inherited' : 'wiki.needsCheck'))
    } else if (action === 'protection') {
      await operations.protect(path, { protection: protection.value, reason: reason.value.trim(), expected_page_revision: page.revision })
      if (!signal.aborted) emit('refresh', false)
    } else if (action !== 'history') {
      await operations.update(path, {
        action, reason: reason.value.trim(), revision_id: revision?.id, expected_page_revision: page.revision,
      })
      if (!signal.aborted) emit('refresh', false)
    }
  } catch (e) {
    if (signal.aborted) return
    if (e instanceof HttpError && e.status === 409) emit('refresh', true)
    else error.value = errorText(e)
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <Modal
    open :title="t('wiki.' + action)" :footer="null" :mask-closable="false"
    :closable="!pending || action === 'history'" :keyboard="!pending || action === 'history'"
    @cancel="close"
  >
    <div v-if="history" class="grid min-w-0 gap-3">
      <strong>{{ history.revision.title }} · v{{ history.revision.version_no }}</strong>
      <span>{{ t('wiki.origin.' + history.revision.origin) }} · {{ format.dateTime(history.revision.published_at) }}
        · {{ history.suppressed ? t('wiki.suppressed') : t('wiki.notSuppressed') }}</span>
      <code>{{ history.revision.id }}</code>
      <span>{{ history.revision.summary }}</span>
      <pre class="max-h-80 overflow-auto whitespace-pre-wrap break-words">{{ history.markdown }}</pre>
      <Button @click="close">{{ t('wiki.close') }}</Button>
    </div>
    <form v-else class="grid gap-4" @submit.prevent="submit">
      <strong>{{ page.school }} · {{ page.short_code }} · {{ t('page.common.revisionValue', { value: page.revision }) }}</strong>
      <span v-if="revision">{{ revision.title }} · v{{ revision.version_no }}</span>
      <Alert v-if="action === 'history'" type="warning" show-icon :message="t('wiki.audit')" />
      <Alert v-if="action === 'suppress'" type="warning" show-icon :message="t('wiki.suppressWarning')" />
      <Alert
        v-if="action === 'hide' || (action === 'suppress' && page.state === 'published' && page.active_revision_id === revision?.id)"
        type="warning" show-icon :message="impact" :description="t('wiki.nonCascade')"
      />
      <Alert v-if="republish && revision" type="warning" show-icon
        :message="t('wiki.republishWarning', { version: revision.version_no })" />
      <label v-if="action === 'rollback'">{{ t('wiki.summary') }}
        <Input v-model:value="summary" name="summary" :maxlength="300" required />
      </label>
      <Select data-testid="wiki-level" v-if="action === 'protection'" v-model:value="protection" :aria-label="t('wiki.protection')"
        :options="levels.map(value => ({ value, label: t('wiki.' + value) }))" />
      <ReasonInput v-model="reason" />
      <Alert v-if="error" type="error" :message="error" role="alert" />
      <Space>
        <Button type="primary" html-type="submit" :danger="republish || action === 'hide' || action === 'suppress'" :loading="pending">
          {{ t(republish ? 'wiki.republish' : 'wiki.' + action) }}
        </Button>
        <Button :disabled="pending && action !== 'history'" @click="close">{{ t('common.cancel') }}</Button>
      </Space>
    </form>
  </Modal>
</template>
