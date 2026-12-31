import { useI18n } from 'vue-i18n'

export function useDecisionLabels() {
  const { t, te } = useI18n()
  function actionLabel(action: string, kind?: string) {
    const target = `page.moderation.reportTarget.${kind}`
    const label = `page.moderation.reportAction.${action}`
    return kind && te(target) && te(label)
      ? t(label, { target: t(target) })
      : t(`page.moderation.actions.${action}`)
  }
  function actionHint(action: string, kind?: string) {
    const hint = `page.moderation.reportHint.${action}`
    return kind && te(`page.moderation.reportTarget.${kind}`) && te(hint)
      ? t(hint)
      : t(`page.moderation.actionHint.${action}`)
  }
  return { actionLabel, actionHint }
}
