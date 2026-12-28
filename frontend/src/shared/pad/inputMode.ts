import { typable } from './keyboard'

// Keys that walk the page rather than type: after one of them the focus ring shows where the
// keyboard is. In a text field the arrows move the caret, so only Tab walks out of it.
const WALK_KEYS = new Set([
  'Tab',
  'ArrowUp',
  'ArrowDown',
  'ArrowLeft',
  'ArrowRight',
  'Home',
  'End',
  'PageUp',
  'PageDown',
])

// inputAfter is the input mode (the document's data-input) after an event: 'gamepad' while the pad
// walks the page, 'keyboard' once a key walks it, none for a finger or a mouse. The focus ring is
// drawn only in the first two. A finger on a phone focuses a field without any ring; a browser
// that matches :focus-visible on such a focus (Safari on iPhone does for a tapped field and for a
// focus a page moves on its own) no longer draws one.
export function inputAfter(mode: string | undefined, e: Event): string | undefined {
  if (!e.isTrusted) return mode
  if (e instanceof KeyboardEvent) {
    if (WALK_KEYS.has(e.key) && (e.key === 'Tab' || !typable(e.target as Element | null))) return 'keyboard'
    // Typing keeps the keyboard's ring where it is; it ends the gamepad's walk.
    return mode === 'gamepad' ? undefined : mode
  }
  // Chrome sends a mousemove of its own when the page changes under a still pointer (a new page,
  // a scroll); only a pointer that really moved counts. A moved mouse ends the gamepad's walk but
  // not the keyboard's: a hand brushing the mouse while tabbing must not lose the ring.
  if (e.type === 'mousemove') {
    const m = e as MouseEvent
    if (Math.hypot(m.movementX, m.movementY) < 3) return mode
    return mode === 'gamepad' ? undefined : mode
  }
  // A press with a finger, a pen or a mouse.
  return undefined
}
