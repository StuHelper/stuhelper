import { toast as sonner } from 'vue-sonner'
import { useI18n } from 'vue-i18n'

export type ToastAction = { label: string; run: () => void }

/** Short confirmations rendered via vue-sonner. A toast with undo or action stays longer. */
export function useToast() {
  const { t } = useI18n()
  return function toast(text: string, undo?: () => void, action?: ToastAction): string | number {
    const duration = undo || action ? 5000 : 2600
    if (action) {
      return sonner(text, {
        duration,
        action: { label: action.label, onClick: () => action.run() },
        ...(undo ? { cancel: { label: t('common.undo'), onClick: () => undo() } } : {}),
      })
    }
    if (undo) {
      return sonner(text, {
        duration,
        action: { label: t('common.undo'), onClick: () => undo() },
      })
    }
    return sonner(text, { duration })
  }
}

export function dismiss(id?: string | number) {
  sonner.dismiss(id)
}

export function clearToasts() {
  sonner.dismiss()
}
