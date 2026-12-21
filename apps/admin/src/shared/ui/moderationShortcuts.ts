/** Leave normal typing, widget navigation and native activation keys to focused controls. */
const interactive = [
  'input',
  'textarea',
  'select',
  'button',
  'a[href]',
  '[contenteditable]:not([contenteditable="false"])',
  '[role="button"]',
  '[role="checkbox"]',
  '[role="tab"]',
  '[role="combobox"]',
  '[role="menuitem"]',
  '[role="switch"]',
  '[role="radio"]',
  '[role="textbox"]',
  '[role="slider"]',
  '.ant-modal-root',
].join(',')

export function isModerationShortcut(event: KeyboardEvent) {
  if (
    event.ctrlKey ||
    event.metaKey ||
    event.altKey ||
    event.defaultPrevented ||
    event.isComposing ||
    event.repeat
  ) {
    return false
  }
  return !(event.target instanceof Element && event.target.closest(interactive))
}
