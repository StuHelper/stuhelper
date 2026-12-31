// WeChat serializes before the view sees a patch. Sharing object references
// with the logic layer can hide a missing setData call in a page test.
export function applyPatch(state: Record<string, unknown>, data: Record<string, unknown>) {
  for (const [key, value] of Object.entries(data)) {
    const path = key.replace(/\[(\d+)\]/g, '.$1').split('.')
    let target = state
    for (let i = 0; i < path.length - 1; i++) {
      if (!Object.hasOwn(target, path[i])) target[path[i]] = /^\d+$/.test(path[i + 1]) ? [] : {}
      target = target[path[i]] as Record<string, unknown>
    }
    target[path.at(-1)!] = structuredClone(value)
  }
}
