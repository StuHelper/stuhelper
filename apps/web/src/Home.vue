<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check } from 'lucide-vue-next'
import { useCapabilities } from '@stuhelper/vue-core'
const { t, te } = useI18n()
const { data } = useCapabilities()
const capabilities = computed(() =>
  (data.value?.enabled ?? []).filter((cap) => te('capability.' + cap)),
)
</script>
<template>
  <section class="hero">
    <h1>
      {{ t('common.intro') }}
      <span>StuHelper</span>
    </h1>
    <h2>{{ t('common.capabilities') }}</h2>
    <ul>
      <li v-for="cap in capabilities" :key="cap">
        <Check :size="18" />
        {{ t('capability.' + cap) }}
      </li>
    </ul>
  </section>
</template>
