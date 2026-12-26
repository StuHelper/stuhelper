import type { Module, Target } from '@stuhelper/client-core'
import { access, session } from '../../runtime/session'
import { t } from '../../runtime/i18n'
import { go } from '../../runtime/routes'

Component({
  properties: { module: String, target: Object },
  data: { visible: false, caption: '' },
  observers: {
    'target,module'(target: Target, module: Module) {
      if (!target || !module) return
      const rights = access(session.principal, module, target)
      this.setData({
        visible: rights.direct || rights.decide || !!rights.reveal,
        caption: t('quick.title'),
      })
    },
  },
  methods: {
    open() {
      const module = this.data.module as Module
      const {
        id,
        school,
        campus,
        state,
        revision,
        signed,
        anonymous,
        featured,
        kind,
        pinned,
        locked,
        post_id,
      } = this.data.target as Target
      // Only public control metadata crosses the route, never a preview or an author.
      go('quick', {
        module,
        target_id: id,
        school,
        state: 'waiting',
        target: JSON.stringify({
          id,
          school,
          campus,
          state,
          revision,
          signed,
          anonymous,
          featured,
          kind,
          pinned,
          locked,
          post_id,
        }),
      })
    },
  },
})
