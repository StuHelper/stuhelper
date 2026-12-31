<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { computed, watch } from 'vue'
import { errorCode } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import { subjectPath } from './paths'
import { useReview } from './api'

// Reviews have no page of their own: a discussion is read and answered inside its review's
// card. A link to a review (from notifications, search, "my reviews" or a shared address)
// opens the course or teacher page with that review pinned at the top, and for a reply,
// its discussion open at the reply.
const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const code = computed(() => String(route.params.code))
const resolved = useReview(() => code.value)
watch(
  resolved.data,
  (entry) => {
    if (!entry || entry.short_code !== code.value || !entry.target_short_code) return
    const query: Record<string, string> = { school: entry.school, review: entry.root_short_code || entry.short_code }
    if (typeof route.query.lang === 'string') query.lang = route.query.lang
    if (entry.root_id) query.reply = entry.id
    else if (typeof route.query.focus_id === 'string') query.reply = route.query.focus_id
    if (entry.target_kind === 'teacher') query.tab = 'mentor'
    void router.replace({ path: subjectPath(entry.target_kind, entry.target_short_code), query })
  },
  { immediate: true },
)
</script>

<template>
  <div class="stack">
    <AsyncState
      skeleton="detail"
      :status="resolved.isError.value ? 'error' : resolved.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(resolved.error.value)"
      @retry="resolved.refetch()"
    >
      <p class="muted">
        {{ t('common.loading') }}
      </p>
    </AsyncState>
  </div>
</template>
