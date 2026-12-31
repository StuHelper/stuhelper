// Called after the platform's controller polyfill. Some JSCore hosts already
// provide a controller, so the platform package leaves partial signals alone.
function throwIfAborted(this: AbortSignal) {
  if (this.aborted) throw this.reason === undefined ? new DOMException('Cancelled', 'AbortError') : this.reason
}

function anySignal(inputs: Iterable<AbortSignal>) {
  const signals = new Set(inputs)
  const controller = new AbortController()
  for (const signal of signals) {
    if (signal.aborted) {
      controller.abort(signal.reason)
      return controller.signal
    }
  }
  function abort(this: AbortSignal) {
    for (const signal of signals) signal.removeEventListener('abort', abort)
    controller.abort(this.reason)
  }
  for (const signal of signals) signal.addEventListener('abort', abort, { once: true })
  return controller.signal
}

function define(target: object, name: string, value: unknown) {
  Object.defineProperty(target, name, { value, configurable: true, writable: true })
}

export function completeAbortSignal() {
  if (typeof AbortController !== 'function') return
  if (typeof AbortSignal !== 'function') {
    const NativeController = AbortController
    const prototype = Object.getPrototypeOf(new NativeController().signal)
    if (prototype && prototype !== Object.prototype && prototype.constructor?.prototype === prototype) {
      define(globalThis, 'AbortSignal', prototype.constructor)
    } else {
      // A controller returning plain objects has no signal prototype to patch.
      // Do not install global methods on Object or Object.prototype.
      define(globalThis, 'AbortSignal', class {})
      define(globalThis, 'AbortController', class extends NativeController {
        constructor() {
          super()
          if (typeof this.signal.throwIfAborted !== 'function')
            define(this.signal, 'throwIfAborted', throwIfAborted)
        }
      })
    }
  }
  if (typeof AbortSignal.prototype.throwIfAborted !== 'function')
    define(AbortSignal.prototype, 'throwIfAborted', throwIfAborted)
  if (typeof AbortSignal.any !== 'function') define(AbortSignal, 'any', anySignal)
}
