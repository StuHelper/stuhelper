import { t } from '../../runtime/i18n'
import { go } from '../../runtime/routes'
Component({
  properties: {
    heading: { type: String, value: '' },
    dir: { type: String, value: 'ltr' },
    back: { type: Boolean, value: false },
    pageName: { type: String, value: '' },
    school: { type: String, value: '' },
    unread: { type: Number, value: 0 },
    unreadKnown: { type: Boolean, value: false },
    bells: { type: Boolean, value: false },
    searchable: { type: Boolean, value: false },
    schedule: { type: Boolean, value: false },
  },
  data: {
    top: 0,
    height: 44,
    rightReserve: 0,
    backLabel: '',
    bellLabel: '',
    searchLabel: '',
    settingsLabel: '',
    scheduleLabel: '',
  },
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
    'heading,school,unread,unreadKnown,dir'() {
      this.setData({
        backLabel: t('common.back'),
        bellLabel: this.data.unreadKnown
          ? t('notifications.unread', { count: this.data.unread })
          : t('notifications.title'),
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
      const top = Math.max(statusBarHeight, capsule.top + (capsule.height - height) / 2)
      this.setData({ rightReserve, height, top })
      this.triggerEvent('measure', { height: top + height })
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
