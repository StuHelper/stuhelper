// Read aria-expanded in Select's own keydown handler, before Vue updates the DOM.
export function stopExpandedSelectEscape(event: KeyboardEvent) {
  if (event.target instanceof Element && event.target.getAttribute('aria-expanded') === 'true') {
    event.stopPropagation();
  }
}

// Bind the key handlers to FormItem so capture runs before DatePicker closes its popup.
export function useDatePickerEscape() {
  let open = false;
  let wasOpen = false;
  return {
    onOpenChange(value: boolean) {
      open = value;
    },
    onKeydownCapture(event: KeyboardEvent) {
      wasOpen = event.key === 'Escape' && open;
    },
    onKeydown(event: KeyboardEvent) {
      if (wasOpen && event.key === 'Escape') event.stopPropagation();
      wasOpen = false;
    },
  };
}
