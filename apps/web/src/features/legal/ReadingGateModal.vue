<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useErrorText } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import {
  useConfirmLegalReading,
  usePublicLegalDocument,
  useStartLegalReading,
  type ReadingStatus,
} from './api'

const props = defineProps<{ open: boolean; slug: string }>()
const emit = defineEmits<{ close: []; confirmed: [] }>()
const { t, locale } = useI18n()
const errorText = useErrorText()
const start = useStartLegalReading()
const confirm = useConfirmLegalReading()
const status = ref<ReadingStatus>()
const doc = usePublicLegalDocument(() => props.open && status.value ? props.slug : '', () => status.value?.version)
const scrolled = ref(false)
const now = ref(Date.now())
const scrollBox = ref<HTMLElement>()
let timer: ReturnType<typeof setInterval> | undefined

function checkScroll() {
  const el = scrollBox.value
  if (!el) return
  if (el.scrollHeight <= el.clientHeight + 24 || el.scrollTop + el.clientHeight >= el.scrollHeight - 24) {
    scrolled.value = true
  }
}

function begin() {
  clearInterval(timer)
  status.value = undefined
  scrolled.value = false
  start.reset()
  confirm.reset()
  if (!props.open || !props.slug) return
  start.mutate(props.slug, {
    onSuccess: (res) => {
      status.value = res
      now.value = Date.now()
      timer = setInterval(() => { now.value = Date.now() }, 500)
    },
  })
}
watch([() => props.open, () => props.slug, locale], begin, { immediate: true, flush: 'sync' })
watch(scrollBox, (el, _, cleanup) => {
  if (!el) return
  void nextTick(checkScroll)
  if (typeof ResizeObserver !== 'undefined') {
    const observer = new ResizeObserver(checkScroll)
    observer.observe(el)
    cleanup(() => observer.disconnect())
  }
}, { flush: 'post' })
onBeforeUnmount(() => clearInterval(timer))

const remainingSeconds = computed(() => {
  const avail = status.value?.available_at
  if (!avail) return status.value?.min_read_seconds ?? 20
  return Math.max(0, Math.ceil((Date.parse(avail) - now.value) / 1000))
})

const canConfirm = computed(
  () =>
    !!status.value && !!doc.data.value &&
    (!status.value.version || status.value.version === doc.data.value.version) &&
    (!status.value.digest || status.value.digest === doc.data.value.digest) &&
    scrolled.value &&
    remainingSeconds.value === 0 &&
    !confirm.isPending.value &&
    !start.isPending.value,
)

function submit() {
  if (!canConfirm.value || !doc.data.value) return
  confirm.mutate(
    {
      slug: props.slug,
      version: doc.data.value.version,
      digest: doc.data.value.digest,
      scrolled_to_end: true,
    },
    {
      onSuccess: () => emit('confirmed'),
    },
  )
}
</script>

<template>
  <SheetDialog
    :open="open"
    :title="doc.data.value?.title || t('legal.readingGate.title')"
    :description="t('legal.readingGate.description')"
    @close="emit('close')"
  >
    <div class="stack">
      <ErrorNotice
        v-if="doc.error.value || start.error.value"
        :code="errorCode(doc.error.value ?? start.error.value)"
        @retry="start.error.value ? begin() : doc.refetch()"
      />
      <div
        v-else-if="doc.data.value"
        ref="scrollBox"
        class="reading-box"
        data-testid="reading-gate-scroll"
        dir="auto"
        @scroll="checkScroll"
        v-html="doc.data.value.html"
      />
      <p v-else class="skeleton"><span aria-hidden="true" /></p>
      <p v-if="!scrolled" class="small muted">{{ t('legal.readingGate.scrollHint') }}</p>
      <p v-if="confirm.error.value" class="notice notice-error" role="alert">
        {{ errorText(confirm.error.value) }}
      </p>
      <div class="form-actions">
        <button
          class="btn btn-primary"
          type="button"
          data-testid="reading-gate-confirm"
          :disabled="!canConfirm"
          @click="submit"
        >
          {{
            remainingSeconds > 0
              ? t('legal.readingGate.waitSeconds', { seconds: remainingSeconds })
              : t('legal.readingGate.confirm')
          }}
        </button>
        <button class="btn btn-ghost" type="button" @click="emit('close')">
          {{ t('common.cancel') }}
        </button>
      </div>
    </div>
  </SheetDialog>
</template>

<style scoped>
.reading-box {
  max-block-size: 50vh;
  overflow-y: auto;
  padding: 1rem;
  border-radius: var(--radius-sm);
  background: var(--fill);
  line-height: 1.7;
  overflow-wrap: anywhere;
}
</style>
