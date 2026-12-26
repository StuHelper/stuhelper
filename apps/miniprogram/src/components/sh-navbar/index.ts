import { t } from '../../runtime/i18n'
import { go } from '../../runtime/routes'
Component({
  options: { styleIsolation: 'apply-shared' },
  properties: {
    heading: String,
    dir: String,
    back: Boolean,
    pageName: String,
    school: String,
    unread: Number,
    bells: Boolean,
    searchable: Boolean,
    schedule: Boolean,
  },
  data: { top: 0, height: 44, rightReserve: 0 },
  lifetimes: {
    attached() {
      this.measure()
    },
  },
  pageLifetimes: {
    resize() {
      this.measure()
    },
  },
  observers: {
    'heading,school,unread'() {
      this.setData({
        backLabel: t('common.back'),
        bellLabel: t('notifications.unread', { count: this.data.unread }),
        searchLabel: t('search.title'),
        settingsLabel: t('nav.settings'),
        scheduleLabel: t('schedule.title'),
      })
    },
  },
  methods: {
    measure() {
      const { windowWidth, statusBarHeight } = wx.getWindowInfo()
      const capsule = wx.getMenuButtonBoundingClientRect()
      const rightReserve = windowWidth - capsule.left + 8
      const height = Math.max(44, capsule.height + 2 * (capsule.top - statusBarHeight))
      this.setData({
        rightReserve,
        height,
        top: Math.max(statusBarHeight, capsule.top + (capsule.height - height) / 2),
      })
    },
    backToParent() {
      if (getCurrentPages().length > 1) wx.navigateBack()
      else go('discover')
    },
    choose() {
      this.triggerEvent('choose')
    },
    open(e: WechatMiniprogram.TouchEvent) {
      go(e.currentTarget.dataset.route)
    },
  },
})
