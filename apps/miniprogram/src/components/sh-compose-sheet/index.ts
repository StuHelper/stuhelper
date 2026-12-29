import { api, onChallenge } from '../../runtime/http'
import { creationActions, go, allowed } from '../../runtime/routes'
import { session } from '../../runtime/session'
import { t } from '../../runtime/i18n'

type Sheet = {
  data: { visible: boolean; openedId: number }
  close(): void
  off?: () => void
  request?: AbortController
}
const emptyDraft = {
  draft: '',
  school: '',
  targetId: '',
  targetKind: '',
  targetAvailable: false,
  draftContext: '',
}
Component({
  properties: {
    dir: { type: String, value: 'ltr' },
    visible: { type: Boolean, value: false },
    panelId: { type: Number, value: 0 },
  },
  data: {
    ...emptyDraft,
    openedId: 0,
    actions: [] as ReturnType<typeof creationActions>,
    title: '',
    scope: '',
    resume: '',
    cancel: '',
  },
  lifetimes: {
    attached(this: Sheet) {
      this.off = onChallenge(() => {
        if (this.data.visible) this.close()
      })
    },
    detached(this: Sheet) {
      this.off?.()
      this.request?.abort()
    },
  },
  observers: {
    'visible, panelId'(
      this: Sheet & { load(): void; setData(data: object): void },
      open: boolean,
      id: number,
    ) {
      if (open ? id === this.data.openedId : !this.data.openedId) return
      this.request?.abort()
      if (!open) return this.setData(emptyDraft)
      this.setData({ ...emptyDraft, openedId: id })
      this.load()
    },
  },
  methods: {
    close() {
      this.triggerEvent('close', { id: this.data.openedId })
    },
    closed() {
      const { visible, openedId } = this.data
      if (visible || !openedId) return
      this.setData({ openedId: 0 })
      this.triggerEvent('closed', { panel: 'compose', id: openedId })
    },
    async load(this: Sheet & { setData(data: object): void }) {
      this.setData({
        actions: creationActions().map((action, index) => ({
          ...action,
          hint: ['publish', 'editor', 'upload'].includes(action.value) ? t('mobile.compose.' + action.value) : ('subtitle' in action ? action.subtitle : ''),
          tone: ['blue', 'orange', 'green', 'purple', 'cyan', 'pink'][index % 6],
        })),
        title: t('mobile.composeTitle'),
        scope: session.schools.find((s) => s.slug === session.school)?.name || t('home.chooseSchool'),
        cancel: t('common.cancel'),
      })
      if (!allowed('editor') || session.principal?.consent_required) return
      this.request = new AbortController()
      const { signal } = this.request
      try {
        const { data } = await api().GET('/api/v1/me/review-drafts', {
          params: { query: { limit: 1 } },
          signal,
        })
        const draft = data?.items[0]
        if (signal.aborted || !draft) return
        const target = draft.target_name.trim()
        const available = !!(target && draft.school && draft.target_id && draft.target_kind)
        const school = session.schools.find((s) => s.slug === draft.school)
        this.setData({
          draft: draft.id,
          school: draft.school,
          targetId: draft.target_id,
          targetKind: draft.target_kind,
          targetAvailable: available,
          draftContext: t('academic.draft.context', {
            school: school?.name || t('common.unknown'),
            target: target || t('academic.draft.targetUnavailable'),
          }),
          resume: available ? t('me.continueEditing') : t('me.reviewTabs.drafts'),
        })
      } catch (error) {
        if (!signal.aborted) console.warn('Draft lookup failed', error)
      }
    },
    select(e: WechatMiniprogram.TouchEvent) {
      const { index } = e.currentTarget.dataset
      const action = this.data.actions[index]
      if (!this.data.visible || !action) return
      this.close()
      go(action.value, 'params' in action ? action.params : {})
    },
    resumeDraft() {
      const { draft, school, targetId, targetKind, targetAvailable, visible } = this.data
      if (!visible || !draft || !school) return
      this.close()
      if (!targetAvailable) return go('drafts', { section: 'drafts', school })
      go('editor', { draft, school, id: targetId, kind: targetKind })
    },
  },
})
