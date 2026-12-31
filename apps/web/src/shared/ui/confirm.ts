import { shallowRef } from 'vue'

// ConfirmHost replaces window.confirm and displays only the latest question.
interface Question { message: string; confirmLabel?: string; resolve: (answer: boolean) => void }
export const question = shallowRef<Question>()

export function askConfirm(message: string, confirmLabel?: string) {
  question.value?.resolve(false)
  return new Promise<boolean>((resolve) => { question.value = { message, confirmLabel, resolve } })
}
export function answerConfirm(answer: boolean) {
  question.value?.resolve(answer)
  question.value = undefined
}
