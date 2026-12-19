<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Draft } from './api'

defineProps<{ latest?: Draft; latestError: string }>()
const emit = defineEmits<{ load: []; restore: []; keep: [] }>()
const { t } = useI18n()
</script>

<template>
  <section
    class="notice notice-warning stack"
  >
    <p>{{ t('academic.editor.conflict') }}</p>
    <div class="row">
      <button
        class="btn btn-sm"
        type="button"
        @click="emit('load')"
      >
        {{ t('academic.editor.loadLatest') }}
      </button>
    </div>
    <p
      v-if="latestError"
      role="alert"
    >
      {{ t('academic.editor.latestUnavailable') }}
    </p>
    <div
      v-if="latest"
      class="stack-sm"
    >
      <h3>{{ latest.payload.title || t('academic.editor.untitled') }}</h3>
      <p class="prewrap small">
        {{ latest.payload.body }}
      </p>
      <div class="row">
        <button
          class="btn btn-sm"
          type="button"
          @click="emit('restore')"
        >
          {{ t('academic.editor.useLatest') }}
        </button>
        <button
          class="btn btn-sm"
          type="button"
          @click="emit('keep')"
        >
          {{ t('academic.editor.keepMine') }}
        </button>
      </div>
    </div>
  </section>
</template>
