// Read aria-expanded in Select's own keydown handler, before Vue updates the DOM.
export function stopExpandedSelectEscape(event: KeyboardEvent) {
  if (event.target instanceof Element && event.target.getAttribute('aria-expanded') === 'true') {
    event.stopPropagation();
  }
}
