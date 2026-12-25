import { useLayoutEffect, type RefObject } from 'react'

// While a window is open the page under it takes no focus and no press: the keyboard and the gamepad stay
// in the window. The focus starts on first; when the window closes it goes to back, or to where it was.
export function useModalFocus(
  open: boolean,
  first: RefObject<HTMLElement | null>,
  back?: RefObject<HTMLElement | null>,
) {
  useLayoutEffect(() => {
    if (!open) return
    const source = back ? back.current : (document.activeElement as HTMLElement | null)
    const shell = document.querySelector('.app-canvas')?.parentElement
    // A window opened from another one leaves the page to it.
    const before = shell?.inert ?? false
    if (shell) shell.inert = true
    first.current?.focus({ preventScroll: true })
    return () => {
      if (shell) shell.inert = before
      source?.focus({ preventScroll: true })
    }
  }, [open, first, back])
}
