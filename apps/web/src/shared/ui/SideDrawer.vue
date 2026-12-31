<script setup lang="ts">
import { watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { X } from 'lucide-vue-next'
import { DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
const { t: tr } = useI18n()
const props = withDefaults(defineProps<{
  open: boolean; title: string; note?: string
  closable?: boolean; maskClosable?: boolean; keyboard?: boolean
}>(), { closable: true, maskClosable: true, keyboard: true })
defineEmits<{ close: [] }>()
let opener: HTMLElement | undefined
watch(() => props.open, (open) => {
  if (open && document.activeElement instanceof HTMLElement) opener = document.activeElement
}, { immediate: true, flush: 'sync' })
function restoreFocus(event: Event) {
  if (!opener?.isConnected) return
  event.preventDefault()
  opener.focus({ preventScroll: true })
}
</script>
<template>
  <DialogRoot
    :open="open"
    @update:open="(value) => { if (!value) $emit('close') }"
  >
    <DialogPortal>
      <DialogOverlay class="d-drawer-overlay" />
      <DialogContent
        class="d-drawer"
        @close-auto-focus="restoreFocus"
        @escape-key-down="!keyboard && $event.preventDefault()"
        @interact-outside="!maskClosable && $event.preventDefault()"
        :aria-describedby="undefined"
      >
        <span
          class="d-drawer-grabber"
          aria-hidden="true"
        />
        <header class="d-drawer-head">
          <div class="stack-sm">
            <DialogTitle as="h2">
              {{ title }}
            </DialogTitle><DialogDescription
              v-if="note"
              class="subtle"
            >
              {{ note }}
            </DialogDescription>
          </div>
          <button
            :disabled="!closable"
            class="btn btn-icon"
            type="button"
            :aria-label="tr('browse.close')"
            @click="$emit('close')"
          >
            <X aria-hidden="true" />
          </button>
        </header>
        <div class="d-drawer-body">
          <slot />
        </div>
        <footer
          v-if="$slots.footer"
          class="d-drawer-foot"
        >
          <slot name="footer" />
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
