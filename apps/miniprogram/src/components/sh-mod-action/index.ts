import type { Module, Target } from '@stuhelper/client-core'
import { t, ui } from '../../runtime/i18n'
import { canModerate, go } from '../../runtime/routes'

Component({
  properties: { module: String, target: Object },
  data: { visible: false, caption: '' },
  observers: {
    'target,module'(target: Target, module: Module) {
      if (!target || !module) return
      this.setData({
        visible: canModerate(module, target),
        dir: ui.dir,
        caption: t('quick.title'),
      })
    },
  },
  methods: {
    open() {
      const module = this.data.module as Module
      if (!canModerate(module, this.data.target as Target)) return
      const {
        id,
        school,
        campus,
        section_id,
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
          section_id,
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
