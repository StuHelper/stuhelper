Component({
  properties: { heading: String, dir: String, back: Boolean },
  data: { reserve: 0 },
  lifetimes: {
    attached() {
      const capsule = wx.getMenuButtonBoundingClientRect()
      this.setData({ reserve: wx.getWindowInfo().windowWidth - capsule.left + 8 })
    },
  },
  methods: {
    backToParent() {
      if (getCurrentPages().length > 1) wx.navigateBack()
      else wx.switchTab({ url: '/pages/discover' })
    },
  },
})
