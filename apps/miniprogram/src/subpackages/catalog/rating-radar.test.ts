import { afterEach, expect, it, vi } from 'vitest'
import compare from './compare.wxml?raw'
import subject from './subject.wxml?raw'
import radar from './rating-radar.wxml?raw'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

it('binds both pages to the canvas and keeps accessible labels outside it', () => {
  expect(radar).toContain('<canvas id="radar" type="2d"')
  expect(radar).toContain('direction: {{dir}}')
  expect(subject).toContain('axes="{{model.bars}}" series="{{model.radar}}"')
  expect(subject).toContain('aria-label="{{item.label}} · {{item.level}}"')
  expect(compare).toContain('axes="{{model.rows}}" series="{{model.radar}}"')
  expect(compare).toContain('aria-label="{{model.items[index].name}} · {{row.label}}')
  expect(compare).toContain('aria-label="{{item.name}} · {{msg[\'compare.sampleCount\']}}')
})

it('draws a five-ring grid and two precise overlays, discarding stale and detached frames', async () => {
  const register = vi.fn()
  vi.stubGlobal('Component', register)
  vi.stubGlobal('wx', {
    getWindowInfo: () => ({ pixelRatio: 2 }),
    nextTick: (callback: () => void) => callback(),
  })
  await import('./rating-radar')
  const { lifetimes, methods, observers, pageLifetimes } = register.mock.calls[0][0]
  const ctx = {
    scale: vi.fn(),
    beginPath: vi.fn(),
    closePath: vi.fn(),
    moveTo: vi.fn(),
    lineTo: vi.fn(),
    stroke: vi.fn(),
    fill: vi.fn(),
    fillStyle: '',
    strokeStyle: '',
    globalAlpha: 1,
  }
  const node = { width: 0, height: 0, getContext: vi.fn(() => ctx) }
  const frame = { node, width: 220, height: 200, color: 'gray' }
  const swatches = [{ backgroundColor: 'blue' }, { backgroundColor: 'green' }]
  const results = [frame, swatches]
  const exec = vi.fn()
  const ref = { fields: vi.fn() }
  const instance = {
    ...methods,
    data: { series: [{ values: [4, 2, 3, 5, 1] }, { values: [1.65, 4.2, 3, 5, 2] }] },
    createSelectorQuery: () => ({ select: () => ref, selectAll: () => ref, exec }),
  }
  lifetimes.ready.call(instance)
  observers['series, theme, dir'].call(instance)
  exec.mock.calls[0][0](results)
  expect(ctx.stroke).not.toHaveBeenCalled()
  exec.mock.calls[1][0](results)
  expect(node).toMatchObject({ width: 440, height: 400 })
  expect(ctx.scale).toHaveBeenCalledWith(2, 2)
  expect(ctx.closePath).toHaveBeenCalledTimes(7)
  expect(ctx.stroke).toHaveBeenCalledTimes(12)
  expect(ctx.fill).toHaveBeenCalledTimes(2)
  expect(ctx.moveTo.mock.calls.at(-1)?.[1]).toBeCloseTo(110 - (107 * 1.65) / 5)
  expect(ctx.strokeStyle).toBe('green')
  expect(ctx.globalAlpha).toBe(1)
  pageLifetimes.resize.call(instance)
  lifetimes.detached.call(instance)
  exec.mock.calls[2][0](results)
  expect(ctx.stroke).toHaveBeenCalledTimes(12)
})
