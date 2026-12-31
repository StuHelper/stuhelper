// The dependency only checks that the constructor exists. Ask it to replace
// incomplete native pairs before the module runs, including hosts without Request.
if (typeof AbortController !== 'undefined' && (typeof AbortSignal === 'undefined' ||
  typeof AbortSignal.any !== 'function' || typeof AbortSignal.prototype.throwIfAborted !== 'function' ||
  !('reason' in AbortSignal.prototype))) {
  Object.assign(globalThis, { __FORCE_INSTALL_ABORTCONTROLLER_POLYFILL: true })
}
