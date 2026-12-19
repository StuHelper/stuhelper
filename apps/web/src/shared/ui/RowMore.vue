<script setup lang="ts">
import { MoreHorizontal } from 'lucide-vue-next'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import type { Component } from 'vue'

// `phoneOnly`: the directories show the same actions as separate icons on wide screens, so their
// menu appears only on phones. Everywhere else the menu is the only way to an action and shows
// at every width.
withDefaults(defineProps<{ label: string; items: { label: string; icon: Component; action: () => void }[]; phoneOnly?: boolean }>(), { phoneOnly: false })
</script>
<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger
      class="btn btn-sm btn-icon btn-quiet"
      :class="{ 'd-row-more': phoneOnly }"
      :aria-label="label"
    >
      <MoreHorizontal aria-hidden="true" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent
        class="menu"
        align="end"
        :side-offset="6"
      >
        <DropdownMenuItem
          v-for="item in items"
          :key="item.label"
          class="menu-item"
          @select="item.action()"
        >
          <component
            :is="item.icon"
            aria-hidden="true"
          />{{ item.label }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
