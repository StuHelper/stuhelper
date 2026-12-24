import { tabs, go, type Route } from '../runtime/routes'
import { ui } from '../runtime/i18n'
Component({
  data: { tabs: tabs(), current: 'discover', dir: ui.dir },
  lifetimes: {
    attached() {
      this.sync()
    },
  },
  pageLifetimes: {
    show() {
      this.sync()
    },
  },
  methods: {
    sync() {
      this.setData({
        current: getCurrentPages().slice(-1)[0]?.route.split('/').pop(),
        tabs: tabs(),
        dir: ui.dir,
      })
    },
    select(e: WechatMiniprogram.CustomEvent<{ value: Route }>) {
      go(e.detail.value)
    },
  },
})
