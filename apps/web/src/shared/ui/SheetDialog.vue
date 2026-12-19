<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { X } from 'lucide-vue-next'
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'

// Modal surface for confirmations and short forms. Reka keeps focus inside and
// returns it to the opener. Closing goes through `close` so that a page can
// refuse while a write is in flight.
// `fixedActions`: the sheet itself does not scroll; one region inside it does (the content marks it
// with flex: 1 and min-block-size: 0) and the last row of actions stays in view, as for a long text
// that must be read before confirming.
// `reading`: a long text read in full, such as the course review FAQ. The sheet is wider than
// `wide` and takes most of the screen height; on phones it fills the screen.
const props = withDefaults(defineProps<{ open: boolean; title: string; description?: string; wide?: boolean; reading?: boolean; fixedActions?: boolean }>(), { description: '', wide: false, reading: false, fixedActions: false })
const { t } = useI18n()
let opener: HTMLElement | undefined
watch(() => props.open, open => {
  if (open && document.activeElement instanceof HTMLElement) opener = document.activeElement
}, { immediate: true, flush: 'sync' })
function restoreFocus(event: Event) {
  if (opener?.isConnected) {
    event.preventDefault()
    opener.focus({ preventScroll: true })
  }
}
const emit = defineEmits<{ close: [] }>()

// The sheet stays visible for a short closing animation after `open` turns
// false. Pages usually clear the state the sheet shows (the chosen item or
// scope) at the same moment, and child components re-render on their own, so
// the live content would flash empty or default text. Just before Vue applies
// the closing update, a copy of the current DOM is taken. The live content is
// hidden and the copy is shown until the sheet leaves the page. The copy is
// inert and is dropped as soon as the sheet opens again.
const live = ref<HTMLElement>()
const still = ref<HTMLElement>()
const closing = ref(false)
watch(() => props.open, open => {
  if (open) {
    closing.value = false
    return
  }
  // A local sign-in sheet must never duplicate the credentials in its closing snapshot.
  if (live.value?.querySelector('input[type=password]')) return
  const copy = live.value?.cloneNode(true)
  if (!(copy instanceof HTMLElement)) return
  closing.value = true
  void nextTick(() => {
    if (!closing.value || !still.value) return
    still.value.replaceChildren(...copy.childNodes)
  })
}, { flush: 'sync' })
</script>

<template>
  <DialogRoot
    :open="open"
    @update:open="(next) => { if (!next) emit('close') }"
  >
    <DialogPortal>
      <DialogOverlay class="sheet-overlay" />
      <DialogContent
        class="sheet"
        :class="{ 'sheet-wide': wide, 'sheet-reading': reading, 'sheet-fixed': fixedActions }"
        v-bind="description ? {} : { 'aria-describedby': undefined }"
        :inert="!open || undefined"
        @close-auto-focus="restoreFocus"
      >
        <div
          v-if="closing"
          ref="still"
          class="sheet-body"
          aria-hidden="true"
        />
        <div
          v-show="!closing"
          ref="live"
          class="sheet-body"
        >
          <span
            class="sheet-grabber"
            aria-hidden="true"
          />
          <!-- The title takes the remaining width and wraps; the close button keeps its own column
               so it never drops to a line of its own on a narrow phone. -->
          <div class="sheet-head">
            <DialogTitle class="sheet-title">
              {{ title }}
            </DialogTitle>
            <button
              class="btn btn-icon sheet-close"
              type="button"
              :aria-label="t('common.close')"
              @click="emit('close')"
            >
              <X aria-hidden="true" />
            </button>
          </div>
          <DialogDescription
            v-if="description"
            class="sheet-description small muted"
          >
            {{ description }}
          </DialogDescription>
          <slot />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
