export type Field = HTMLInputElement | HTMLTextAreaElement

// openKeyboard asks the keyboard to type into the field.
export function openKeyboard(field: Field) {
  window.dispatchEvent(new CustomEvent<Field>('pad:keyboard', { detail: field }))
}

// typable is a field the keyboard can type into.
export function typable(el: Element | null): el is Field {
  if (el instanceof HTMLTextAreaElement) return !el.readOnly && !el.disabled
  return (
    el instanceof HTMLInputElement &&
    ['text', 'email', 'password', 'search', 'url', 'tel', 'number'].includes(el.type) &&
    !el.readOnly &&
    !el.disabled
  )
}
