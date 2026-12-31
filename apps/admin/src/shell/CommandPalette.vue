<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import { Input, Modal, Tag } from 'ant-design-vue'
import { ArrowRight, Search } from 'lucide-vue-next'
import type { ClientRoute } from '@stuhelper/client-core'

const props = defineProps<{ menus: ClientRoute[]; target: (path: string) => RouteLocationRaw }>()
const commandPaletteOpen = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const router = useRouter()
const query = ref('')
const activeIndex = ref(0)
const searchInput = ref<HTMLInputElement | null>(null)
const entries = computed(() => {
  const lower = query.value.trim().toLowerCase()
  return props.menus
    .map(({ path, meta }) => ({
      key: path,
      label: t(meta.title),
      group: path,
    }))
    .filter(
      (entry) =>
        entry.label.toLowerCase().includes(lower) || entry.key.toLowerCase().includes(lower),
    )
})

watch(entries, () => {
  activeIndex.value = 0
})

watch(commandPaletteOpen, async (open) => {
  if (!open) {
    query.value = ''
    activeIndex.value = 0
    return
  }
  await nextTick()
  searchInput.value?.focus()
})

function keydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    commandPaletteOpen.value = !commandPaletteOpen.value
    return
  }
  if (!commandPaletteOpen.value || event.isComposing || event.keyCode === 229 ||
      !(event.target instanceof HTMLInputElement) || !event.target.closest('[data-testid="command-palette-modal"]')) return
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (entries.value.length > 0) {
      activeIndex.value = (activeIndex.value + 1) % entries.value.length
      void nextTick(() => {
        document
          .getElementById(`admin-cmd-${activeIndex.value}`)
          ?.scrollIntoView({ block: 'nearest' })
      })
    }
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (entries.value.length > 0) {
      activeIndex.value = (activeIndex.value - 1 + entries.value.length) % entries.value.length
      void nextTick(() => {
        document
          .getElementById(`admin-cmd-${activeIndex.value}`)
          ?.scrollIntoView({ block: 'nearest' })
      })
    }
  } else if (event.key === 'Enter') {
    const selected = entries.value[activeIndex.value]
    if (selected) {
      event.preventDefault()
      navigate(selected)
    }
  }
}
window.addEventListener('keydown', keydown)
onBeforeUnmount(() => window.removeEventListener('keydown', keydown))
function navigate(entry: { key: string }) {
  commandPaletteOpen.value = false
  void router.push(props.target(entry.key))
}
</script>

<template>
  <Modal
    v-model:open="commandPaletteOpen"
    :footer="null"
    :closable="true"
    :width="560"
    :title="t('shell.command.title')"
  >
    <div class="flex flex-col gap-3" data-testid="command-palette-modal">
      <Input
        ref="searchInput"
        v-model:value="query"
        :placeholder="t('shell.command.placeholder')"
        :aria-label="t('shell.command.placeholder')"
        allow-clear
        size="large"
      >
        <template #prefix>
          <Search class="size-4 text-muted-foreground" aria-hidden="true" />
        </template>
      </Input>

      <div v-if="entries.length === 0" class="py-6 text-center text-sm text-muted-foreground">
        {{ t('shell.command.empty') }}
      </div>

      <ul
        v-else
        class="m-0 flex max-h-80 list-none flex-col gap-1 overflow-y-auto p-0"
        role="listbox"
      >
        <li v-for="(entry, index) in entries" :key="entry.key" role="none">
          <button
            :id="`admin-cmd-${index}`"
            type="button"
            role="option"
            :aria-selected="index === activeIndex"
            class="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border-0 px-3 py-2 text-start text-sm transition-colors"
            :class="
              index === activeIndex
                ? 'bg-accent text-foreground font-medium'
                : 'bg-transparent text-foreground hover:bg-muted'
            "
            @click="navigate(entry)"
            @focus="activeIndex = index" @mouseenter="activeIndex = index"
          >
            <span class="flex min-w-0 items-center gap-2">
              <ArrowRight
                class="size-4 shrink-0 text-muted-foreground rtl:rotate-180"
                aria-hidden="true"
              />
              <span class="truncate">{{ entry.label }}</span>
            </span>
            <Tag class="!m-0 shrink-0">{{ entry.group }}</Tag>
          </button>
        </li>
      </ul>
    </div>
  </Modal>
</template>
