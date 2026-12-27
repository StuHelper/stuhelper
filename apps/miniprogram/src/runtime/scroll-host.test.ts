import { afterEach, expect, it, vi } from 'vitest'
import { ScrollHost } from './scroll-host'

afterEach(() => { vi.unstubAllGlobals() })

it.each(['skyline', 'webview'] as const)('uses one %s scroll and refresh owner and discards stale commands', async (renderer) => {
  const pageScrollTo = vi.fn(), stopPullDownRefresh = vi.fn()
  vi.stubGlobal('wx', { pageScrollTo, stopPullDownRefresh })
  const controller = new AbortController()
  const page = { renderer, setData: vi.fn(), perform: vi.fn<() => Promise<void>>().mockResolvedValue(undefined), model: { more: false } }
  const scroll = new ScrollHost(page, controller.signal, 7)
  expect(scroll.readPosition()).toBe(7)
  scroll.record(40)
  expect(scroll.readPosition()).toBe(40)
  scroll.restorePosition(100)
  scroll.scrollToTop()
  scroll.revealAnchor('heading-42', -96)
  scroll.revealAnchor('bad selector')
  await Promise.all([scroll.startRefresh(), scroll.startRefresh()])
  await scroll.requestNextPage()
  page.model.more = true
  await scroll.requestNextPage()
  expect(page.perform.mock.calls).toEqual([['load'], ['more']])
  if (renderer === 'webview') {
    expect(pageScrollTo).toHaveBeenCalledTimes(3)
    expect(stopPullDownRefresh).toHaveBeenCalledOnce()
    expect(page.setData).not.toHaveBeenCalled()
  } else {
    expect(pageScrollTo).not.toHaveBeenCalled()
    expect(stopPullDownRefresh).not.toHaveBeenCalled()
    expect(page.setData).toHaveBeenCalledWith({ scrollAnchor: 'heading-42' })
    expect(page.setData).toHaveBeenLastCalledWith({ refreshing: false })
  }
  controller.abort()
  vi.clearAllMocks()
  scroll.restorePosition(55)
  await scroll.startRefresh()
  await scroll.requestNextPage()
  expect(pageScrollTo).not.toHaveBeenCalled()
  expect(page.setData).not.toHaveBeenCalled()
  expect(page.perform).not.toHaveBeenCalled()
})
