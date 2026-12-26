import { api, onChallenge } from '../../runtime/http'
import { creationActions, go, allowed } from '../../runtime/routes'
import { session } from '../../runtime/session'
import { t } from '../../runtime/i18n'

type Sheet = {
  data: { visible: boolean }
  close(): void
  off?: () => void
  request?: AbortController
}
Component({
  options: { styleIsolation: 'apply-shared' },
  properties: { dir: String, visible: Boolean },
  data: { draft: '', school: '', actions: [] as ReturnType<typeof creationActions> },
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
    visible(this: Sheet & { load(): void; setData(data: object): void }, open: boolean) {
      this.request?.abort()
      this.setData({ draft: '', school: '' })
      if (open) this.load()
    },
  },
  methods: {
    close() {
      this.triggerEvent('close')
    },
    async load(this: Sheet & { setData(data: object): void }) {
      this.setData({
        actions: creationActions(),
        title: t('nav.create'),
        resume: t('me.continueEditing'),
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
        if (!signal.aborted && draft) this.setData({ draft: draft.id, school: draft.school })
      } catch (error) {
        if (!signal.aborted) console.warn('Draft lookup failed', error)
      }
    },
    select(e: WechatMiniprogram.TouchEvent) {
      const { index } = e.currentTarget.dataset
      const action = this.data.actions[index]
      this.close()
      go(action.value, 'params' in action ? action.params : {})
    },
    resumeDraft() {
      const { draft, school } = this.data
      this.close()
      go('editor', { draft, school })
    },
  },
})
