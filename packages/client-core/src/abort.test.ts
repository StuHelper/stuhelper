import { afterEach, expect, it, vi } from 'vitest'
import { createWechatTransport } from './miniprogram'

afterEach(() => vi.unstubAllGlobals())

function partialHost(mode: 'controller' | 'any' | 'throwIfAborted') {
  class Signal extends EventTarget {
    aborted = false
    reason: unknown
  }
  class Controller {
    signal = new Signal()
    abort(reason: unknown = new DOMException('Aborted', 'AbortError')) {
      if (this.signal.aborted) return
      this.signal.aborted = true
      this.signal.reason = reason
      this.signal.dispatchEvent(new Event('abort'))
    }
  }
  if (mode === 'any') Object.assign(Signal.prototype, {
    throwIfAborted(this: Signal) { if (this.aborted) throw this.reason },
  })
  if (mode === 'throwIfAborted')
    Object.assign(Signal, { any: (signals: Signal[]) => signals[0] })
  vi.stubGlobal('AbortController', Controller)
  vi.stubGlobal('AbortSignal', mode === 'controller' ? undefined : Signal)
  createWechatTransport({ request: vi.fn() })
}

it.each(['controller', 'any'] as const)('repairs partial JSCore host %s before the first file operation', mode => {
  partialHost(mode)
  const a = new AbortController()
  const b = new AbortController()
  const remove = vi.spyOn(a.signal, 'removeEventListener')
  const reason = new Error('cancelled')
  const signal = AbortSignal.any([a.signal, b.signal, a.signal])
  signal.throwIfAborted()
  b.abort(reason)
  expect(remove).toHaveBeenCalledOnce()
  expect(signal.aborted).toBe(true)
  expect(signal.reason).toBe(reason)
  expect(() => signal.throwIfAborted()).toThrow(reason)
  a.abort()
  expect(signal.reason).toBe(reason)
})

it('checks already aborted inputs before installing any listeners', () => {
  partialHost('any')
  const a = new AbortController()
  const b = new AbortController()
  b.abort('stop')
  const add = vi.spyOn(a.signal, 'addEventListener')
  expect(AbortSignal.any([a.signal, b.signal]).reason).toBe('stop')
  expect(add).not.toHaveBeenCalled()
  expect(AbortSignal.any([]).aborted).toBe(false)
})

it('fills only the missing throwing method and preserves the host reason', () => {
  partialHost('throwIfAborted')
  const controller = new AbortController()
  const reason = new Error('reason')
  controller.abort(reason)
  expect(() => controller.signal.throwIfAborted()).toThrow(reason)
  expect(AbortSignal.any([controller.signal])).toBe(controller.signal)
})

it('leaves the complete platform pair and methods unchanged', () => {
  const any = AbortSignal.any
  const check = AbortSignal.prototype.throwIfAborted
  createWechatTransport({ request: vi.fn() })
  expect(AbortSignal.any).toBe(any)
  expect(AbortSignal.prototype.throwIfAborted).toBe(check)
})

it('does not modify Object when the only controller exposes a plain signal object', () => {
  class Controller {
    signal = { aborted: false, reason: undefined as unknown }
    abort(reason?: unknown) {
      this.signal.aborted = true
      this.signal.reason = reason
    }
  }
  vi.stubGlobal('AbortController', Controller)
  vi.stubGlobal('AbortSignal', undefined)
  createWechatTransport({ request: vi.fn() })
  const ctrl = new AbortController()
  ctrl.abort(new Error('stopped'))
  expect(() => ctrl.signal.throwIfAborted()).toThrow('stopped')
  expect(Object.hasOwn(Object, 'any')).toBe(false)
  expect(Object.hasOwn(Object.prototype, 'throwIfAborted')).toBe(false)
})
