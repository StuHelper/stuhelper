import type { Binding } from './page'

// Use the observed renderer so a Skyline candidate that falls back to WebView
// still uses native page scrolling. Each view owns its callbacks and position.
export class ScrollHost {
  private top: number
  private refreshing = false
  private readonly local: boolean

  constructor(
    private readonly page: Pick<Binding, 'renderer' | 'perform' | 'setData' | 'model'>,
    private readonly signal: AbortSignal,
    initial = 0,
  ) {
    this.top = initial
    this.local = page.renderer === 'skyline'
  }

  readPosition() {
    return this.top
  }

  record(top: number) {
    if (!this.signal.aborted && Number.isFinite(top)) this.top = Math.max(0, top)
  }

  restorePosition(top: number, duration = 0) {
    if (this.signal.aborted) return
    this.record(top)
    if (this.local) this.page.setData({ scrollTop: this.top, scrollAnchor: '' })
    else wx.pageScrollTo({ scrollTop: this.top, duration })
  }

  scrollToTop() {
    this.restorePosition(0, 180)
  }

  revealAnchor(id: string, offsetTop = 0, duration?: number) {
    if (this.signal.aborted || !/^[a-z][\w-]*$/i.test(id)) return
    if (this.local) this.page.setData({ scrollAnchor: id })
    else wx.pageScrollTo({ selector: '#' + id, offsetTop, duration })
  }

  async startRefresh() {
    if (this.signal.aborted || this.refreshing) return
    this.refreshing = true
    if (this.local) this.page.setData({ refreshing: true })
    try {
      await this.page.perform('load')
    } finally {
      this.finishRefresh()
    }
  }

  finishRefresh() {
    if (!this.refreshing) return
    this.refreshing = false
    if (!this.local) wx.stopPullDownRefresh()
    else if (!this.signal.aborted) this.page.setData({ refreshing: false })
  }

  requestNextPage() {
    if (!this.signal.aborted && this.page.model?.more) return this.page.perform('more')
  }
}
