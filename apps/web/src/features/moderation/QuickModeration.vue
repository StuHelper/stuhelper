<script setup lang="ts">
import { computed, defineAsyncComponent, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ShieldCheck } from 'lucide-vue-next'
import { useRuntime } from '@stuhelper/vue-core'
import RowMore from '../../shared/ui/RowMore.vue'
import { access, type Module, type Target } from './quick'

const QuickModerationDrawer = defineAsyncComponent(() => import('./QuickModerationDrawer.vue'))
const props = defineProps<{ module: Module; target: Target }>()
const { t } = useI18n()
const { principal, sessionEpoch, denialEpoch } = useRuntime()
const rights = computed(() => access(principal.value, props.module, props.target))
const open = ref(false)
function close() {
  open.value = false
}
watch([sessionEpoch, denialEpoch, () => props.target.id, () => props.target.revision], close, {
  flush: 'sync',
})
onDeactivated(close)
</script>
<template>
  <div v-if="rights.direct || rights.decide || rights.reveal" class="quick-menu" @click.stop>
    <RowMore
      :label="t('quick.title')"
      :items="[{ label: t('quick.title'), icon: ShieldCheck, action: () => (open = true) }]"
    />
    <QuickModerationDrawer
      v-if="open"
      :target="target"
      :module="module"
      :rights="rights"
      @close="close"
    />
  </div>
</template>
<style scoped>
.quick-menu {
  margin-inline-start: auto;
  flex: none;
}
</style>
