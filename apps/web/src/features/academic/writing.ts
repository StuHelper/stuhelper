import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

// How many review editors are open. While one is, the
// shell hides the global "write a review" entries: they would open a second, competing editor
// and the floating one covers the form's lower edge on phones.
const openEditors = ref(0)
export const writingReview = computed(() => openEditors.value > 0)

/** Called once by an editor component; counts it as open while it is mounted. */
export function useWritingPresence() {
  onMounted(() => { openEditors.value++ })
  onBeforeUnmount(() => { openEditors.value = Math.max(0, openEditors.value - 1) })
}
