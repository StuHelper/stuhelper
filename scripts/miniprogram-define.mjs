export const MINIPROGRAM_GLOBAL_DEFINE = {
  global: 'globalThis',
  URL: 'globalThis.URL',
  URLSearchParams: 'globalThis.URLSearchParams',
}

// Keep display helpers used by tab pages out of account's lazy subpackage.
export const MINIPROGRAM_CODE_SPLITTING = {
  groups: [{ name: 'shared-display', test: /packages\/client-core\/src\/display\.ts$/, priority: 10 }],
}
